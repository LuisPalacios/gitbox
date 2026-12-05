package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/launch"
	"github.com/LuisPalacios/gitbox/pkg/pathkey"
	"github.com/LuisPalacios/gitbox/pkg/rpc"
	"github.com/LuisPalacios/gitbox/pkg/status"
	"github.com/LuisPalacios/gitbox/pkg/terminals"
)

// gitIn runs git in dir for a fixture, without the user's config.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(git.GitBin(), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(dir, ".no-gitconfig"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// worktreeFixture is a clone with two linked worktrees, the second one's
// folder deleted. It returns the clone and both worktree folders.
func worktreeFixture(t *testing.T) (clone, present, gone string) {
	t.Helper()
	base := t.TempDir()
	clone = filepath.Join(base, "clone")
	gitIn(t, base, "init", "--quiet", "--initial-branch=main", clone)
	gitIn(t, clone, "-c", "user.name=T", "-c", "user.email=t@e", "commit", "--quiet", "--allow-empty", "-m", "first")
	present, gone = filepath.Join(base, "clone-feature"), filepath.Join(base, "clone-gone")
	gitIn(t, clone, "worktree", "add", "--quiet", "-b", "feature", present)
	gitIn(t, clone, "worktree", "add", "--quiet", "-b", "gone", gone)
	if err := os.WriteFile(filepath.Join(present, "notes.txt"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	return clone, present, gone
}

// sameFolder compares two folders after resolving symbolic links (macOS
// temp folders live behind /var -> /private/var).
func sameFolder(a, b string) bool {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		r, _ := filepath.EvalSymlinks(filepath.Dir(p))
		return filepath.Join(r, filepath.Base(p))
	}
	return resolve(a) == resolve(b)
}

// The behavioural smoke of #521 on the local side: the status of a clone
// with two worktrees, one deleted, reaches the window as rows with their
// folder, branch and changes, and a launch from the present one runs in
// its folder with the parent account's harness profile.
func TestWorktreeRowsLaunchInWorktreeFolder(t *testing.T) {
	clone, present, gone := worktreeFixture(t)
	row := toStatusResult(status.CheckContext(context.Background(), clone))
	if len(row.Worktrees) != 2 {
		t.Fatalf("worktrees = %+v", row.Worktrees)
	}
	var live, missing WorktreeDTO
	for _, w := range row.Worktrees {
		switch {
		case sameFolder(w.Path, present):
			live = w
		case sameFolder(w.Path, gone):
			missing = w
		}
	}
	if live.Branch != "feature" || live.Missing || !live.ChangesKnown || live.Untracked != 1 {
		t.Errorf("present worktree = %+v", live)
	}
	if missing.Branch != "gone" || !missing.Missing || missing.ChangesKnown {
		t.Errorf("missing worktree = %+v", missing)
	}
	// The row shows each path from ~ inside the home folder (#574).
	if live.ShortPath == "" || live.ShortPath != pathkey.ShortHome(live.Path) {
		t.Errorf("present worktree short path = %q for %q", live.ShortPath, live.Path)
	}

	var folders []string
	var launches []terminals.Launch
	old := localLaunch
	t.Cleanup(func() { localLaunch = old })
	localLaunch = func(path string, l terminals.Launch) error {
		folders = append(folders, path)
		launches = append(launches, l)
		return nil
	}
	a := shellTerminalApp(t)
	profile := filepath.Join(t.TempDir(), "claude work")
	setProfiles(a, "github-alice", map[string]string{"claude": profile})
	if err := a.OpenInAIHarness("github-alice", live.Path, "claude", nil); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenProfile(live.Path, "term"); err != nil {
		t.Fatal(err)
	}
	if len(folders) != 2 || folders[0] != live.Path || folders[1] != live.Path {
		t.Fatalf("launch folders = %q, want the worktree %q twice", folders, live.Path)
	}
	script := launches[0].Args[len(launches[0].Args)-1]
	if want := "export CLAUDE_CONFIG_DIR=" + launch.ShellQuotePOSIX(profile) + ";"; !strings.HasPrefix(script, want) {
		t.Errorf("harness script = %q, want the parent account's profile %q", script, want)
	}
	if strings.Contains(strings.Join(launches[1].Args, " "), "CLAUDE_CONFIG_DIR") {
		t.Errorf("a plain terminal got the harness profile: %q", launches[1].Args)
	}
}

// failingWorktreeList answers git worktree list with a failure whose output
// names a path and a branch, and runs everything else with real git.
type failingWorktreeList struct{ inner git.Runner }

const leakMarker = "/secret/worktree-path refs/heads/private-branch"

func (f failingWorktreeList) Run(ctx context.Context, req git.Request) (git.Result, error) {
	if slices.Contains(req.Args, "worktree") {
		return git.Result{Stderr: []byte("fatal: " + leakMarker), ExitCode: 128}, errors.New("exit status 128")
	}
	return f.inner.Run(ctx, req)
}

// A failed worktree listing shows no worktrees and puts nothing of git's
// output, no path and no branch, into the row (the error boundary rule).
func TestWorktreeListingFailureLeaksNothing(t *testing.T) {
	clone, _, _ := worktreeFixture(t)
	git.SetRunnerForTest(t, failingWorktreeList{inner: git.Default})
	row := toStatusResult(status.CheckContext(context.Background(), clone))
	if row.State != "no upstream" || row.Error != "" || row.Problem != nil || len(row.Worktrees) != 0 {
		t.Errorf("row = %+v", row)
	}
	data, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	for part := range strings.FieldsSeq(leakMarker) {
		if strings.Contains(string(data), part) {
			t.Errorf("the row carries %q: %s", part, data)
		}
	}
	// Positive control: the listing itself fails, and its error keeps the
	// output out of its text.
	_, listErr := git.LinkedWorktrees(context.Background(), clone)
	if listErr == nil {
		t.Fatal("the stubbed listing did not fail")
	}
	if strings.Contains(listErr.Error(), "private-branch") || strings.Contains(userMsg(listErr), "private-branch") {
		t.Errorf("the listing error carries git output: %q / %q", listErr, userMsg(listErr))
	}
}

// In a remote window the worktree list comes from the host (AC10): the
// host's status of its clone reaches GetAllStatus with the worktrees.
func TestRemoteStatusCarriesHostWorktrees(t *testing.T) {
	path := contractConfig(t)
	clone := loadConfig(t, path).Sources["acct"].Repos["org/repo"].CloneFolder
	wt := filepath.Join(filepath.Dir(clone), "repo-feature")
	gitIn(t, clone, "worktree", "add", "--quiet", "-b", "feature", wt)
	link := serveRemote(t, path, nil)
	rows := link.Remote.GetAllStatus()
	if len(rows) != 1 || len(rows[0].Worktrees) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	if w := rows[0].Worktrees[0]; !sameFolder(w.Path, wt) || w.Branch != "feature" || !w.ChangesKnown {
		t.Errorf("worktree = %+v, want %s on feature", w, wt)
	}
}

// A hostile host's worktrees arrive as text, cut to the cap in every
// status payload, and a launch with one of their paths is checked before
// anything starts.
func TestHostileWorktrees(t *testing.T) {
	spawned := recordRemoteSpawn(t)
	controlBranch := "evil\x1b[31m\r\n<b>branch</b>"
	many := make([]WorktreeDTO, status.MaxWorktrees+3)
	for i := range many {
		many[i] = WorktreeDTO{Path: "/srv/wt", Branch: "b"}
	}
	hostile := StatusResult{Source: "a", Repo: "r", State: "clean", WorktreesOmitted: -7,
		Worktrees: []WorktreeDTO{{Path: hostileText[0], Branch: controlBranch}, {Path: "../../etc", Branch: hostileText[1]}}}
	big := StatusResult{Source: "a", Repo: "big", State: "clean", Worktrees: many, WorktreesOmitted: 4}
	h := startHostile(t, map[string]rpc.Handler{
		"GetAllStatus": rpc.Func(func() []StatusResult { return []StatusResult{hostile, big} }),
	})
	attachSession(t, h.app)
	checkRows := func(where string, rows []StatusResult) {
		t.Helper()
		for _, row := range rows {
			switch row.Repo {
			case "r":
				if len(row.Worktrees) != 2 || row.Worktrees[0].Branch != controlBranch || row.Worktrees[0].Path != hostileText[0] {
					t.Errorf("%s: the hostile worktrees were changed: %+v", where, row.Worktrees)
				}
				if row.WorktreesOmitted != 0 {
					t.Errorf("%s: a negative omitted count stayed %d", where, row.WorktreesOmitted)
				}
			case "big":
				if len(row.Worktrees) != status.MaxWorktrees || row.WorktreesOmitted != 7 {
					t.Errorf("%s: %d worktrees, %d omitted; want %d and 7", where, len(row.Worktrees), row.WorktreesOmitted, status.MaxWorktrees)
				}
			}
		}
	}
	rows := h.app.GetAllStatus()
	if len(rows) != 2 {
		t.Fatalf("GetAllStatus = %d rows", len(rows))
	}
	checkRows("GetAllStatus", rows)

	var seq uint64
	emitHost := func(name string, payload any) {
		seq++
		h.srv.Emit(name, Envelope[any]{EventMetadata: EventMetadata{Schema: eventSchema, OperationID: "1", Sequence: seq}, Payload: payload})
	}
	emitHost("status:updated", []StatusResult{hostile, big})
	emitHost("status:batch", StatusBatch{PassID: 1, Revision: 1, Items: []StatusResult{hostile, big}})
	emitHost("status:one", big)
	checkRows("status:updated", h.waitEvent(t, "status:updated")[0].args[0].([]StatusResult))
	checkRows("status:batch", h.waitEvent(t, "status:batch")[0].args[0].(StatusBatch).Items)
	checkRows("status:one", []StatusResult{h.waitEvent(t, "status:one")[0].args[0].(StatusResult)})

	for _, w := range rows[0].Worktrees {
		if err := h.app.OpenProfile(w.Path, "wezterm-default"); !codeIs(err, "not_available_remote_path") {
			t.Errorf("OpenProfile in the worktree %.20q = %v", w.Path, err)
		}
		if err := h.app.OpenInAIHarness("", w.Path, "claude", nil); !codeIs(err, "not_available_remote_path") {
			t.Errorf("OpenInAIHarness in the worktree %.20q = %v", w.Path, err)
		}
	}
	if len(*spawned) != 0 {
		t.Errorf("a refused launch started %+v", *spawned)
	}
}
