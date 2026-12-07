package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/harness"
	"github.com/LuisPalacios/gitbox/pkg/rpc"
)

// recordDesktop replaces startDesktop with a recorder for goos, so no real
// app starts, and returns the command lines it was handed.
func recordDesktop(t *testing.T, goos string) *[][]string {
	t.Helper()
	var got [][]string
	prevStart, prevOS := startDesktop, desktopGOOS
	startDesktop = func(argv []string) error {
		got = append(got, argv)
		return nil
	}
	desktopGOOS = goos
	t.Cleanup(func() { startDesktop, desktopGOOS = prevStart, prevOS })
	return &got
}

// desktopEntries is a local list with both catalog apps installed, as the
// sync writes them.
var desktopEntries = []config.AIHarnessEntry{
	{Name: "ChatGPT", Command: "OpenAI.Codex_2p2nqsd0c76g0", Source: harness.SourceDetected, Kind: config.AIHarnessKindDesktop},
	{Name: "Claude Desktop", Command: "Claude_pzs8sxrjxfjjc", Source: harness.SourceDetected, Kind: config.AIHarnessKindDesktop},
	{Name: "Claude Code", Command: "claude", Source: harness.SourceDetected},
}

// desktopApp is a local window with desktopEntries and the account
// github-alice, whose folder exists; it returns the app and that folder.
func desktopApp(t *testing.T, entries []config.AIHarnessEntry) (*App, string) {
	t.Helper()
	a := appWithProfilesAndHarnesses(t, nil, nil, nil, entries)
	dir := accountFolder(a.cfg, "github-alice")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return a, dir
}

// Every OS gets the catalog's launch for a clone folder and for the account
// folder (empty path), and the result says whether the folder was passed.
func TestOpenInAIDesktopAppLaunches(t *testing.T) {
	cases := []struct {
		goos, name string
		argv       func(folder string) []string
		passed     bool
	}{
		{"windows", "ChatGPT", func(f string) []string {
			return []string{"rundll32.exe", "url.dll,FileProtocolHandler", "codex://threads/new?path=" + escapeForTest(f)}
		}, true},
		{"windows", "Claude Desktop", func(f string) []string {
			return []string{"rundll32.exe", "url.dll,FileProtocolHandler", "claude://code/new?folder=" + escapeForTest(f)}
		}, true},
		{"darwin", "ChatGPT", func(f string) []string {
			return []string{"open", "codex://threads/new?path=" + escapeForTest(f)}
		}, true},
		{"darwin", "Claude Desktop", func(f string) []string {
			return []string{"open", "claude://code/new?folder=" + escapeForTest(f)}
		}, true},
	}
	for _, c := range cases {
		a, accountDir := desktopApp(t, desktopEntries)
		clone := t.TempDir()
		got := recordDesktop(t, c.goos)
		for _, folder := range []struct{ path, want string }{{clone, clone}, {"", accountDir}} {
			res, err := a.OpenInAIDesktopApp("github-alice", folder.path, c.name)
			if err != nil || res.FolderPassed != c.passed {
				t.Errorf("%s on %s, path %q = %+v, %v", c.name, c.goos, folder.path, res, err)
				continue
			}
			if last := (*got)[len(*got)-1]; !reflect.DeepEqual(last, c.argv(folder.want)) {
				t.Errorf("%s on %s started %q, want %q", c.name, c.goos, last, c.argv(folder.want))
			}
		}
	}
}

// escapeForTest is the folder link's encoding as the window would see it.
func escapeForTest(folder string) string {
	app, _ := harness.DesktopAppByName("ChatGPT")
	argv, _, _ := app.LaunchArgv("windows", folder)
	return argv[len(argv)-1][len("codex://threads/new?path="):]
}

// A launch is refused before any command line is built, and nothing
// starts, when the app or the folder is not acceptable.
func TestOpenInAIDesktopAppRefusals(t *testing.T) {
	missing := append([]config.AIHarnessEntry(nil), desktopEntries...)
	missing[1].Missing = true
	notDesktop := []config.AIHarnessEntry{{Name: "Claude Desktop", Command: "claude", Source: harness.SourceUser}}
	clone := t.TempDir()
	cases := []struct {
		label   string
		entries []config.AIHarnessEntry
		account string
		path    string
		name    string
		want    error
	}{
		{"unknown app", desktopEntries, "github-alice", clone, "Notepad", errDesktopUnknown},
		{"CLI tool", desktopEntries, "github-alice", clone, "Claude Code", errDesktopUnknown},
		{"missing app", missing, "github-alice", clone, "Claude Desktop", errDesktopUnknown},
		{"entry not desktop", notDesktop, "github-alice", clone, "Claude Desktop", errDesktopUnknown},
		{"relative path", desktopEntries, "github-alice", "src/app", "ChatGPT", errDesktopFolder},
		{"path that does not exist", desktopEntries, "github-alice", filepath.Join(clone, "gone"), "ChatGPT", errDesktopFolder},
		{"path that is a file", desktopEntries, "github-alice", writeFile(t, clone), "ChatGPT", errDesktopFolder},
		{"unknown account", desktopEntries, "nobody", "", "ChatGPT", errDesktopFolder},
	}
	for _, c := range cases {
		a, _ := desktopApp(t, c.entries)
		got := recordDesktop(t, "windows")
		if _, err := a.OpenInAIDesktopApp(c.account, c.path, c.name); !errors.Is(err, c.want) {
			t.Errorf("%s = %v, want %v", c.label, err, c.want)
		}
		if len(*got) != 0 {
			t.Errorf("%s started %q", c.label, *got)
		}
	}

	// A launcher that does not start is a failure without its command line.
	a, _ := desktopApp(t, desktopEntries)
	recordDesktop(t, "windows")
	startDesktop = func([]string) error { return errors.New(`exec: "explorer.exe": file does not exist`) }
	if _, err := a.OpenInAIDesktopApp("github-alice", clone, "ChatGPT"); !errors.Is(err, errDesktopLaunchFailed) {
		t.Errorf("failed launcher = %v", err)
	}
	// A row with no launch for this OS is refused before anything starts.
	got := recordDesktop(t, "plan9")
	if _, err := a.OpenInAIDesktopApp("github-alice", clone, "ChatGPT"); !errors.Is(err, harness.ErrDesktopUnavailable) {
		t.Errorf("no launch mode = %v", err)
	}
	if len(*got) != 0 {
		t.Errorf("an unavailable app started %q", *got)
	}
}

func writeFile(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// On Linux, gtk-launch runs when installed; otherwise gio launch opens the
// .desktop file the detection probe finds, and nothing else.
func TestOpenInAIDesktopAppLinuxLauncher(t *testing.T) {
	a, _ := desktopApp(t, desktopEntries)
	clone := t.TempDir()
	got := recordDesktop(t, "linux")
	prevLook, prevProbe := desktopLookPath, desktopProbeFn
	t.Cleanup(func() { desktopLookPath, desktopProbeFn = prevLook, prevProbe })

	desktopLookPath = func(string) (string, error) { return "/usr/bin/gtk-launch", nil }
	if _, err := a.OpenInAIDesktopApp("github-alice", clone, "Claude Desktop"); err != nil ||
		!reflect.DeepEqual((*got)[0], []string{"gtk-launch", "claude-desktop"}) {
		t.Errorf("gtk-launch = %q, %v", *got, err)
	}

	desktopLookPath = func(string) (string, error) { return "", os.ErrNotExist }
	desktopProbeFn = func() harness.DesktopProbe {
		return func(harness.DesktopApp) string { return "/usr/share/applications/claude-desktop.desktop" }
	}
	if _, err := a.OpenInAIDesktopApp("github-alice", clone, "Claude Desktop"); err != nil ||
		!reflect.DeepEqual((*got)[1], []string{"gio", "launch", "/usr/share/applications/claude-desktop.desktop"}) {
		t.Errorf("gio launch = %q, %v", *got, err)
	}

	desktopProbeFn = func() harness.DesktopProbe { return func(harness.DesktopApp) string { return "" } }
	if _, err := a.OpenInAIDesktopApp("github-alice", clone, "Claude Desktop"); !errors.Is(err, errDesktopUnknown) || len(*got) != 2 {
		t.Errorf("no launcher and no desktop file = %v, started %q", err, *got)
	}
}

// A remote window never starts a desktop app: the bound call is refused
// before anything runs, the CLI launch path refuses a desktop app's name or
// detected command, and the host serves no desktop launch.
func TestRemoteWindowRefusesDesktopApps(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	got := recordDesktop(t, "windows")
	h := startHostile(t, map[string]rpc.Handler{})
	attachSession(t, h.app)

	for _, name := range []string{"ChatGPT", "Claude Desktop"} {
		if _, err := h.app.OpenInAIDesktopApp("", "/srv/repo", name); !codeIs(err, "not_available_remote") {
			t.Errorf("OpenInAIDesktopApp(%s) in a remote window = %v", name, err)
		}
		if _, err := h.app.OpenInAIDesktopApp("acct", "", name); !codeIs(err, "not_available_remote") {
			t.Errorf("OpenInAIDesktopApp(%s) for an account in a remote window = %v", name, err)
		}
	}
	for _, command := range []string{"ChatGPT", "Claude Desktop", "Claude_pzs8sxrjxfjjc", "/Applications/Claude.app"} {
		if err := h.app.OpenInAIHarness("", "/srv/repo", command, nil); !codeIs(err, "harness_not_allowed") {
			t.Errorf("OpenInAIHarness(%q) in a remote window = %v", command, err)
		}
	}
	if len(*got) != 0 || len(*spawned) != 0 {
		t.Errorf("a refused launch started %q, %+v", *got, *spawned)
	}
	for _, name := range servedMethods {
		if name == "OpenInAIDesktopApp" {
			t.Error("the server serves OpenInAIDesktopApp")
		}
	}
}
