package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

// switchClone is a clone on main with a local branch topic one file ahead
// and a remote branch origin/feature with no local branch.
func switchClone(t *testing.T) (dir string, run func(args ...string) string) {
	t.Helper()
	dir = t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "global.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_COUNT", "0")
	run = func(args ...string) string {
		t.Helper()
		cmd := exec.Command(git.GitBin(), args...)
		cmd.Dir = dir
		cmd.Env = git.Environ()
		git.HideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "--initial-branch=main")
	run("config", "user.name", "Test Author")
	run("config", "user.email", "test@example.invalid")
	run("commit", "-q", "--allow-empty", "-m", "First")
	run("switch", "-q", "-c", "topic")
	if err := os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("topic\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "topic.txt")
	run("commit", "-q", "-m", "Topic")
	run("switch", "-q", "main")
	run("remote", "add", "origin", "https://example.invalid/org/repo.git")
	run("update-ref", "refs/remotes/origin/feature", "topic")
	return dir, run
}

func switchConfig(dir string) *config.Config {
	return &config.Config{
		Accounts: map[string]config.Account{"account-a": {Provider: "gitea", URL: "https://example.invalid", Username: "alice"}},
		Sources: map[string]config.Source{
			"account-a": {Account: "account-a", Repos: map[string]config.Repo{"org/repo": {CloneFolder: dir}}},
		},
	}
}

func TestGraphActionRegistry(t *testing.T) {
	app := reflect.TypeFor[*App]()
	seen := map[string]bool{}
	for _, action := range graphActions {
		if action.id == "" || seen[action.id] {
			t.Errorf("action id %q is empty or repeated", action.id)
		}
		seen[action.id] = true
		if len(action.kinds) == 0 || action.preflight == nil {
			t.Errorf("%s has no kinds or no preflight", action.id)
		}
		for _, kind := range action.kinds {
			if kind != graphNodeCommit && kind != graphNodeLocal && kind != graphNodeRemote {
				t.Errorf("%s applies to unknown kind %q", action.id, kind)
			}
		}
		if _, ok := methodClass[action.method]; !ok {
			t.Errorf("%s runs %s, which has no classification", action.id, action.method)
		}
		if _, ok := app.MethodByName(action.method); !ok {
			t.Errorf("%s runs %s, which is not a bound method", action.id, action.method)
		}
	}
	if info := methodClass["SwitchBranch"]; !info.Mutating || info.Class != classRemote {
		t.Errorf("SwitchBranch is classified %+v; want a REMOTE mutation", info)
	}
}

func actionByID(list []GraphActionDTO, id string) (GraphActionDTO, bool) {
	i := slices.IndexFunc(list, func(a GraphActionDTO) bool { return a.ID == id })
	if i < 0 {
		return GraphActionDTO{}, false
	}
	return list[i], true
}

func TestGetGraphActions(t *testing.T) {
	dir, _ := switchClone(t)
	a := newTestApp(withCfg(switchConfig(dir)), withRefreshClosed())
	for _, tc := range []struct {
		kind, name, hash string
		want             GraphActionDTO
	}{
		{"commit", "", strings.Repeat("a", 40), GraphActionDTO{Reason: graphReasonNotBranch}},
		{"local", "topic", "", GraphActionDTO{Available: true, Target: "topic"}},
		{"local", "main", "", GraphActionDTO{Reason: "current", Target: "main"}},
		{"remote", "origin/feature", "", GraphActionDTO{Available: true, Target: "feature", Creates: true}},
		{"local", "gone", "", GraphActionDTO{Reason: "missing"}},
	} {
		got := a.GetGraphActions("account-a", "org/repo", tc.kind, tc.name, tc.hash)
		if got.Error != "" || len(got.Actions) != 1 {
			t.Fatalf("%s %s: %+v", tc.kind, tc.name, got)
		}
		want := tc.want
		want.ID, want.Method, want.Mutating = "switch", "SwitchBranch", true
		if got.Actions[0] != want {
			t.Errorf("%s %s: got %+v, want %+v", tc.kind, tc.name, got.Actions[0], want)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := a.GetGraphActions("account-a", "org/repo", "local", "topic", "")
	if sw, _ := actionByID(got.Actions, "switch"); sw.Available || sw.Reason != "dirty" || sw.Count != 1 {
		t.Errorf("dirty clone: %+v", got)
	}
	if bad := a.GetGraphActions("account-a", "org/repo", "tag", "v1", ""); bad.Error == "" || bad.Actions == nil || len(bad.Actions) != 0 {
		t.Errorf("unknown kind: %+v", bad)
	}
	if missing := a.GetGraphActions("account-a", "org/other", "local", "main", ""); missing.Error == "" || len(missing.Actions) != 0 {
		t.Errorf("unknown clone: %+v", missing)
	}

	// A read-only host lists the action, unavailable.
	ro := newTestApp(withCfg(switchConfig(dir)), withRefreshClosed(), withReadOnly())
	got = ro.GetGraphActions("account-a", "org/repo", "local", "topic", "")
	if sw, _ := actionByID(got.Actions, "switch"); sw.Available || sw.Reason != graphReasonReadOnly {
		t.Errorf("read-only host: %+v", got)
	}
}

// A new action joins the menu with a registry row alone: it shows on the
// kinds it names and nowhere else.
func TestGraphActionsTakeATestOnlyEntry(t *testing.T) {
	dir, _ := switchClone(t)
	saved := graphActions
	t.Cleanup(func() { graphActions = saved })
	graphActions = append(slices.Clone(saved), graphAction{
		id: "test-only", kinds: []string{graphNodeRemote, graphNodeCommit}, method: "GetRepoGraph",
		preflight: func(_ context.Context, _ string, node graphNode) (graphActionState, error) {
			if node.kind == graphNodeCommit {
				return graphActionState{reason: "testReason", count: 3}, nil
			}
			return graphActionState{}, nil
		},
	})
	a := newTestApp(withCfg(switchConfig(dir)), withRefreshClosed(), withReadOnly())
	ids := func(kind, name string) []string {
		var out []string
		for _, action := range a.GetGraphActions("account-a", "org/repo", kind, name, "").Actions {
			out = append(out, action.ID)
		}
		return out
	}
	if got := ids("remote", "origin/feature"); !slices.Equal(got, []string{"switch", "test-only"}) {
		t.Errorf("remote menu = %v", got)
	}
	if got := ids("local", "topic"); !slices.Equal(got, []string{"switch"}) {
		t.Errorf("local menu = %v", got)
	}
	commit := a.GetGraphActions("account-a", "org/repo", "commit", "", "")
	entry, ok := actionByID(commit.Actions, "test-only")
	// A read stays available on a read-only host.
	if !ok || entry.Mutating || entry.Available || entry.Reason != "testReason" || entry.Count != 3 {
		t.Errorf("test-only entry = %+v", commit)
	}
}

func TestSwitchBranch(t *testing.T) {
	dir, run := switchClone(t)
	events := &recordingSink{}
	a := newTestApp(withCfg(switchConfig(dir)), withEvents(events))

	got, err := a.SwitchBranch("account-a", "org/repo", "topic", false)
	if err != nil || !got.OK || got.Branch != "topic" || got.Previous != "main" || got.Files != 1 || got.Created {
		t.Fatalf("SwitchBranch = %+v, %v", got, err)
	}
	if branch := run("symbolic-ref", "--short", "HEAD"); branch != "topic" {
		t.Fatalf("HEAD is on %q", branch)
	}
	statuses := events.named("status:action")
	if len(statuses) != 1 {
		t.Fatalf("status:action events = %+v", statuses)
	}
	if st, ok := statuses[0].args[0].(StatusResult); !ok || st.Repo != "org/repo" || st.Branch != "topic" {
		t.Fatalf("status:action = %+v", statuses[0].args)
	}

	// A retried switch changes nothing.
	if again, err := a.SwitchBranch("account-a", "org/repo", "topic", false); err != nil || !again.OK || again.Files != 0 {
		t.Fatalf("second SwitchBranch = %+v, %v", again, err)
	}

	// A remote-only branch becomes a local branch that tracks it.
	got, err = a.SwitchBranch("account-a", "org/repo", "origin/feature", true)
	if err != nil || !got.OK || !got.Created || got.Branch != "feature" || got.Previous != "topic" {
		t.Fatalf("remote SwitchBranch = %+v, %v", got, err)
	}
	if upstream := run("rev-parse", "--abbrev-ref", "feature@{upstream}"); upstream != "origin/feature" {
		t.Fatalf("feature tracks %q", upstream)
	}

	// Unsaved changes refuse the switch with their count.
	if err := os.WriteFile(filepath.Join(dir, "topic.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = a.SwitchBranch("account-a", "org/repo", "main", false)
	if err != nil || got.OK || got.Blocked != "dirty" || got.Count != 1 || got.Error != "" {
		t.Fatalf("dirty SwitchBranch = %+v, %v", got, err)
	}
	if branch := run("symbolic-ref", "--short", "HEAD"); branch != "feature" {
		t.Fatalf("a refused switch moved HEAD to %q", branch)
	}

	if _, err := a.SwitchBranch("account-a", "org/other", "main", false); err == nil {
		t.Fatal("SwitchBranch on an unknown clone succeeded")
	}
}

func TestSwitchBranchRefusedOnReadOnlyHost(t *testing.T) {
	dir, run := switchClone(t)
	a := newTestApp(withCfg(switchConfig(dir)), withRefreshClosed(), withReadOnly())
	got, err := a.SwitchBranch("account-a", "org/repo", "topic", false)
	if err == nil || got.OK || toUserError(err).Code != "remote.read_only" {
		t.Fatalf("read-only SwitchBranch = %+v, %v; want remote.read_only", got, err)
	}
	if branch := run("symbolic-ref", "--short", "HEAD"); branch != "main" {
		t.Fatalf("a read-only host switched to %q", branch)
	}
}
