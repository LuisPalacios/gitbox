package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/launch"
	"github.com/LuisPalacios/gitbox/pkg/terminals"
)

// stubGitHubCLI makes the GitHub CLI check see gh installed and active as
// active (empty: no login for the host), without starting a process.
func stubGitHubCLI(t *testing.T, active string) {
	t.Helper()
	oldPath, oldActive := ghLookPath, ghActive
	t.Cleanup(func() { ghLookPath, ghActive = oldPath, oldActive })
	ghLookPath = func(string) (string, error) { return "/opt/bin/gh", nil }
	ghActive = func(_ context.Context, gh, host string) (string, bool) {
		if gh != "/opt/bin/gh" || host == "" || active == "" {
			return "", false
		}
		return active, true
	}
}

// stubNoGitHubCLI makes gh missing.
func stubNoGitHubCLI(t *testing.T) {
	t.Helper()
	oldPath := ghLookPath
	t.Cleanup(func() { ghLookPath = oldPath })
	ghLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
}

// recordLocalLaunch replaces localLaunch and returns what each local
// launch resolved, without starting anything.
func recordLocalLaunch(t *testing.T) *[]terminals.Launch {
	t.Helper()
	var got []terminals.Launch
	old := localLaunch
	t.Cleanup(func() { localLaunch = old })
	localLaunch = func(_ string, l terminals.Launch) error {
		got = append(got, l)
		return nil
	}
	return &got
}

// shellTerminalApp is an app whose default profile hosts /bin/sh, so a
// harness launch goes through launch.HarnessInShellEnv on every OS.
func shellTerminalApp(t *testing.T) *App {
	t.Helper()
	apps := []config.TerminalApp{{ID: "term", Name: "Term", Command: "/usr/bin/true", ArgsTemplate: []string{"--", launch.TokenShellCommand, launch.TokenShellArgs}}}
	shells := []config.ShellEntry{{ID: "sh", Name: "sh", Command: "/bin/sh"}}
	profiles := []config.TerminalProfile{{ID: "term", Name: "Term", TerminalID: "term", ShellID: "sh", Default: true}}
	return appWithProfilesAndHarnesses(t, apps, shells, profiles, []config.AIHarnessEntry{{Name: "Claude Code", Command: "claude"}})
}

func setProfiles(a *App, key string, profiles map[string]string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	acct := a.cfg.Accounts[key]
	acct.HarnessProfiles = profiles
	a.cfg.Accounts[key] = acct
}

// A harness launched for an account with a profile carries the account's
// config folder variable into the harness's shell; without one the launch
// is exactly as before (#520 AC4, AC6).
func TestOpenInAIHarnessCarriesProfile(t *testing.T) {
	launches := recordLocalLaunch(t)
	a := shellTerminalApp(t)
	folder := filepath.Join(t.TempDir(), "claude work")

	if err := a.OpenInAIHarness("github-alice", "/repo", "/Users/me/.local/bin/claude", nil); err != nil {
		t.Fatal(err)
	}
	plain := (*launches)[0]
	if strings.Contains(strings.Join(plain.Args, " "), "CLAUDE_CONFIG_DIR") {
		t.Fatalf("an account without a profile changed the env: %q", plain.Args)
	}
	if err := a.OpenInAIHarness("", "/repo", "claude", nil); err != nil {
		t.Fatal(err)
	}

	setProfiles(a, "github-alice", map[string]string{"claude": folder, "codex": filepath.Join(t.TempDir(), "codex")})
	if err := a.OpenInAIHarness("github-alice", "/repo", "/Users/me/.local/bin/claude", nil); err != nil {
		t.Fatal(err)
	}
	got := (*launches)[2].Args
	want := "export CLAUDE_CONFIG_DIR=" + launch.ShellQuotePOSIX(folder) + "; '/Users/me/.local/bin/claude'"
	if !strings.HasPrefix(got[len(got)-1], want) {
		t.Errorf("harness script = %q, want prefix %q", got[len(got)-1], want)
	}
	if strings.Contains(strings.Join(got, " "), "CODEX_HOME") {
		t.Errorf("another harness's variable leaked into the launch: %q", got)
	}
	// The same harness from the account folder.
	if err := os.MkdirAll(filepath.Join(a.cfg.Global.Roots[0], "github-alice"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.cfg.Sources = map[string]config.Source{"github-alice": {Account: "github-alice"}}
	if err := a.OpenAccountInAIHarness("github-alice", "claude", nil); err != nil {
		t.Fatal(err)
	}
	if got := (*launches)[3].Args; !strings.Contains(got[len(got)-1], "export CLAUDE_CONFIG_DIR=") {
		t.Errorf("account launch script = %q", got[len(got)-1])
	}
	// A hand-edited relative folder refuses the launch instead of running
	// the harness as its default account.
	setProfiles(a, "github-alice", map[string]string{"claude": "relative"})
	before := len(*launches)
	if err := a.OpenInAIHarness("github-alice", "/repo", "claude", nil); err == nil || len(*launches) != before {
		t.Errorf("relative profile launched: %v", err)
	}
	if err := a.OpenInAIHarness("nobody", "/repo", "claude", nil); err == nil {
		t.Error("an unknown account launched")
	}
	// Plain terminals never get harness variables.
	setProfiles(a, "github-alice", map[string]string{"claude": folder})
	if err := a.OpenProfile("/repo", "term"); err != nil {
		t.Fatal(err)
	}
	if last := (*launches)[len(*launches)-1]; strings.Contains(strings.Join(last.Args, " "), "CLAUDE_CONFIG_DIR") {
		t.Errorf("a plain terminal carried the variable: %q", last.Args)
	}
}

func TestCheckGitHubCLIAccount(t *testing.T) {
	a := shellTerminalApp(t)
	a.cfg.Accounts["gitea-bob"] = config.Account{Provider: "gitea", URL: "https://git.example.org", Username: "bob", Name: "B", Email: "b@e"}

	stubGitHubCLI(t, "Work-Account")
	got, err := a.CheckGitHubCLIAccount("github-alice")
	if want := (GitHubCLICheck{Host: "github.com", Active: "Work-Account", Username: "alice", Mismatch: true}); err != nil || got != want {
		t.Errorf("mismatch = %+v, %v; want %+v", got, err, want)
	}
	stubGitHubCLI(t, "ALICE")
	if got, err := a.CheckGitHubCLIAccount("github-alice"); err != nil || got.Mismatch {
		t.Errorf("a case-only difference is a match: %+v, %v", got, err)
	}
	stubGitHubCLI(t, "")
	if got, err := a.CheckGitHubCLIAccount("github-alice"); err != nil || got != (GitHubCLICheck{}) {
		t.Errorf("no login for the host = %+v, %v", got, err)
	}
	stubGitHubCLI(t, "Work-Account")
	if got, err := a.CheckGitHubCLIAccount("gitea-bob"); err != nil || got != (GitHubCLICheck{}) {
		t.Errorf("a non-GitHub account = %+v, %v", got, err)
	}
	stubNoGitHubCLI(t)
	if got, err := a.CheckGitHubCLIAccount("github-alice"); err != nil || got != (GitHubCLICheck{}) {
		t.Errorf("gh missing = %+v, %v", got, err)
	}
	if _, err := a.CheckGitHubCLIAccount("nobody"); err == nil {
		t.Error("an unknown account answered")
	}
}

// A check from an untrusted host keeps names only when they look like
// names, and recomputes the mismatch itself.
func TestSanitizeGitHubCLICheck(t *testing.T) {
	ok := GitHubCLICheck{Host: "github.com", Active: "work", Username: "alice", Mismatch: true}
	if got := sanitizeGitHubCLICheck(ok); got != ok {
		t.Errorf("valid check changed: %+v", got)
	}
	if got := sanitizeGitHubCLICheck(GitHubCLICheck{Host: "github.com", Active: "Alice", Username: "alice", Mismatch: true}); got.Mismatch {
		t.Errorf("a host's mismatch flag was trusted: %+v", got)
	}
	for _, bad := range []GitHubCLICheck{
		{Host: "github.com", Active: "gho_" + strings.Repeat("x", 30), Username: "alice", Mismatch: true},
		{Host: "github.com", Active: "a b", Username: "alice", Mismatch: true},
		{Host: "-oProxy", Active: "work", Username: "alice", Mismatch: true},
		{Host: "github.com", Active: "work", Username: "alice\nrm", Mismatch: true},
	} {
		if got := sanitizeGitHubCLICheck(bad); got != (GitHubCLICheck{}) {
			t.Errorf("sanitize(%+v) = %+v", bad, got)
		}
	}
}

// The account editor saves only absolute folders and rejects files; a
// missing folder is saved and flagged on the account (#520 AC5).
func TestUpdateAccountHarnessProfiles(t *testing.T) {
	path := seedConfig(t, "gitbox.json", nil)
	a := newTestApp(withCfgPath(path))
	a.be().Init(context.Background())
	t.Cleanup(a.closeSession)
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	req := func(p map[string]string) UpdateAccountRequest {
		return UpdateAccountRequest{Key: "acct", Provider: "github", URL: "https://github.com", Username: "alice", Name: "Alice", Email: "a@e", HarnessProfiles: p}
	}
	for _, bad := range []map[string]string{{"claude": "rel/dir"}, {"claude": file}, {"aider": dir}, {"nope": dir}} {
		if err := a.UpdateAccount(req(bad)); err == nil {
			t.Errorf("UpdateAccount accepted %v", bad)
		}
	}
	missing := filepath.Join(dir, "codex-later")
	if err := a.UpdateAccount(req(map[string]string{"claude": dir, "codex": missing})); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig(t, path).Accounts["acct"].HarnessProfiles; got["claude"] != dir || got["codex"] != missing {
		t.Fatalf("saved profiles = %v", got)
	}
	cfg, err := a.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]map[string]string{"acct": {"codex": "missing"}}; !reflect.DeepEqual(cfg.HarnessProfileIssues, want) {
		t.Errorf("HarnessProfileIssues = %v, want %v", cfg.HarnessProfileIssues, want)
	}
	if err := a.UpdateAccount(req(nil)); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig(t, path).Accounts["acct"].HarnessProfiles; got != nil {
		t.Fatalf("clearing left %v", got)
	}
	if cfg, _ := a.GetConfig(); cfg.HarnessProfileIssues != nil {
		t.Errorf("issues after clearing = %v", cfg.HarnessProfileIssues)
	}
}

func TestSanitizeProfileIssues(t *testing.T) {
	dto := ConfigDTO{Accounts: map[string]config.Account{"a": {}}, HarnessProfileIssues: map[string]map[string]string{
		"a":     {"claude": "missing", "codex": "<script>", strings.Repeat("k", 80): "invalid"},
		"ghost": {"claude": "missing"},
	}}
	sanitizeProfileIssues(&dto)
	if want := map[string]map[string]string{"a": {"claude": "missing"}}; !reflect.DeepEqual(dto.HarnessProfileIssues, want) {
		t.Errorf("sanitized = %v, want %v", dto.HarnessProfileIssues, want)
	}
}

func TestHarnessProfileTargets(t *testing.T) {
	got := newTestApp().HarnessProfileTargets()
	names := map[string]string{}
	for _, h := range got {
		names[h.Command] = h.Variable
	}
	if want := map[string]string{"claude": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME", "copilot": "COPILOT_HOME", "vibe": "VIBE_HOME"}; !reflect.DeepEqual(names, want) {
		t.Errorf("targets = %v, want %v", names, want)
	}
}

// TestLaunchAsCloneAccountSmoke is the automated smoke of #520: a fake gh
// (a real process) is active on another account, and the clone's account
// has a Claude Code profile. The harness launch starts with the profile's
// variable, and the check that follows names both accounts. The fake gh
// records its argv: the check must run only `gh config get`.
func TestLaunchAsCloneAccountSmoke(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake gh is a POSIX script")
	}
	bin := t.TempDir()
	argvLog := filepath.Join(bin, "argv.log")
	gh := filepath.Join(bin, "gh")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + launch.ShellQuotePOSIX(argvLog) + "\n" +
		"if [ \"$1 $2 $3 $4 $5\" = 'config get --host github.com user' ]; then echo Work-Account; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(gh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := ghLookPath
	t.Cleanup(func() { ghLookPath = old })
	ghLookPath = func(string) (string, error) { return gh, nil }

	launches := recordLocalLaunch(t)
	a := shellTerminalApp(t)
	folder := filepath.Join(t.TempDir(), ".claude-alice")
	setProfiles(a, "github-alice", map[string]string{"claude": folder})

	if err := a.OpenInAIHarness("github-alice", "/repo", "claude", nil); err != nil {
		t.Fatalf("the launch must start: %v", err)
	}
	if got := (*launches)[0].Args; !strings.Contains(got[len(got)-1], "export CLAUDE_CONFIG_DIR="+launch.ShellQuotePOSIX(folder)+"; 'claude'") {
		t.Errorf("launch script = %q", got[len(got)-1])
	}
	check, err := a.CheckGitHubCLIAccount("github-alice")
	if want := (GitHubCLICheck{Host: "github.com", Active: "Work-Account", Username: "alice", Mismatch: true}); err != nil || check != want {
		t.Errorf("check = %+v, %v; want %+v", check, err, want)
	}
	data, err := os.ReadFile(argvLog)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "config get --host github.com user" {
		t.Errorf("gh ran %q", got)
	}
}

// A bare-shell profile, which openTerminalRawAt starts through `cmd /C
// start` on Windows, gets the account's folder as process environment and
// never on its command line (#520).
func TestBareShellHarnessGetsProcessEnv(t *testing.T) {
	launches := recordLocalLaunch(t)
	shells := []config.ShellEntry{{ID: "sh", Name: "sh", Command: "/bin/sh"}}
	profiles := []config.TerminalProfile{{ID: "bare-sh", ShellID: "sh", Default: true}}
	a := appWithProfilesAndHarnesses(t, nil, shells, profiles, nil)
	folder := filepath.Join(t.TempDir(), "claude work")
	setProfiles(a, "github-alice", map[string]string{"claude": folder})
	if err := a.OpenInAIHarness("github-alice", "/repo", "claude", nil); err != nil {
		t.Fatal(err)
	}
	l := (*launches)[0]
	if l.Env["CLAUDE_CONFIG_DIR"] != folder || !l.IsConsole || strings.Contains(strings.Join(l.Args, " "), "CLAUDE_CONFIG_DIR") {
		t.Errorf("bare launch = %+v", l)
	}
}
