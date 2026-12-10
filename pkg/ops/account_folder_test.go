package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

func failedStepCode(report StepReport, name CredentialStep, code string) bool {
	for _, step := range report.Steps {
		if !step.OK && step.Name == name && step.Err == code {
			return true
		}
	}
	return false
}

// folderAccount adds account old with a source keyed like it and one repo
// cloned at its standard place.
func folderAccount(t *testing.T, cfg *config.Config) string {
	t.Helper()
	if err := AddAccount(cfg, "old", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddRepo("old", "alice/repo", config.Repo{}); err != nil {
		t.Fatal(err)
	}
	return makeClone(t, cfg, "old", "alice/repo", "https://alice@github.com/alice/repo.git")
}

func repoPath(cfg *config.Config, source, repo string) string {
	return status.RepoPath(cfg, source, repo, cfg.Sources[source].Repos[repo])
}

// AC1: new clones of a renamed account go to the folder with the new name.
func TestRenameAccount_NewClonesGoToTheNewFolder(t *testing.T) {
	_, cfg := isolate(t)
	folderAccount(t, cfg)
	if err := renameAccountInMemory(t, cfg, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddRepo("new", "alice/next", config.Repo{}); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanClone(cfg, "new", "alice/next")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cfg.Global.Roots[0], "new", "alice", "next"); plan.Dest != want {
		t.Fatalf("new clone goes to %q, want %q", plan.Dest, want)
	}
	if _, err := os.Stat(filepath.Join(cfg.Global.Roots[0], "old")); !os.IsNotExist(err) {
		t.Errorf("old folder survived: %v", err)
	}
}

// AC3: an account whose clones live elsewhere has no folder to move.
func TestRenameAccount_NoFolderOnDiskMovesNothing(t *testing.T) {
	root, cfg := isolate(t)
	if err := AddAccount(cfg, "old", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(root, "git", "adopted", "alice", "repo")
	if err := cfg.AddRepo("old", "alice/repo", config.Repo{CloneFolder: elsewhere}); err != nil {
		t.Fatal(err)
	}
	clone := makeClone(t, cfg, "old", "alice/repo", "https://alice@github.com/alice/repo.git")
	if clone != elsewhere {
		t.Fatalf("fixture clone at %s", clone)
	}
	plan := PlanAccountFolder(cfg, "old", "new", false)
	if !plan.Follows || len(plan.Moves) != 0 || plan.Clones != 0 || plan.Conflict != "" {
		t.Fatalf("plan = %+v", plan)
	}
	if want := filepath.Join(cfg.Global.Roots[0], "new"); plan.Target != want {
		t.Errorf("target = %q, want %q", plan.Target, want)
	}
	if err := renameAccountInMemory(t, cfg, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if got := repoPath(cfg, "new", "alice/repo"); got != elsewhere || !git.IsRepo(got) {
		t.Fatalf("adopted clone resolves to %q", got)
	}
	for _, name := range []string{"old", "new"} {
		if _, err := os.Stat(filepath.Join(cfg.Global.Roots[0], name)); !os.IsNotExist(err) {
			t.Errorf("folder %s appeared: %v", name, err)
		}
	}
}

// AC9: a folder the config names explicitly keeps its name.
func TestRenameAccount_ExplicitFolderStays(t *testing.T) {
	_, cfg := isolate(t)
	if err := AddAccount(cfg, "old", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	src := cfg.Sources["old"]
	src.Folder = "custom"
	cfg.Sources["old"] = src
	if err := cfg.AddRepo("old", "alice/repo", config.Repo{}); err != nil {
		t.Fatal(err)
	}
	clone := makeClone(t, cfg, "old", "alice/repo", "https://alice@github.com/alice/repo.git")
	plan := PlanAccountFolder(cfg, "old", "new", false)
	if plan.Follows || len(plan.Moves) != 0 || plan.Target != filepath.Join(cfg.Global.Roots[0], "custom") {
		t.Fatalf("plan = %+v", plan)
	}
	if err := renameAccountInMemory(t, cfg, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if cfg.Sources["new"].Folder != "custom" || repoPath(cfg, "new", "alice/repo") != clone || !git.IsRepo(clone) {
		t.Fatalf("explicit folder changed: %+v", cfg.Sources["new"])
	}
}

// A folder another source shares stays where it is.
func TestPlanAccountFolder_SharedFolderStays(t *testing.T) {
	_, cfg := isolate(t)
	folderAccount(t, cfg)
	if err := AddAccount(cfg, "other", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	src := cfg.Sources["other"]
	src.Folder = "old"
	cfg.Sources["other"] = src
	if plan := PlanAccountFolder(cfg, "old", "new", false); plan.Follows || len(plan.Moves) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
}

// AC6: a folder name another source uses refuses the rename.
func TestPlanAccountFolder_NewNameUsedByAnotherSource(t *testing.T) {
	_, cfg := isolate(t)
	folderAccount(t, cfg)
	if err := AddAccount(cfg, "other", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	src := cfg.Sources["other"]
	src.Folder = "new"
	cfg.Sources["other"] = src
	if plan := PlanAccountFolder(cfg, "old", "new", false); plan.Conflict != FolderExists {
		t.Fatalf("plan = %+v", plan)
	}
}

// AC6: without the old folder, an existing new one still refuses a fresh
// rename, but a resumed rename takes it as already moved.
func TestPlanAccountFolder_ExistingNewFolder(t *testing.T) {
	_, cfg := isolate(t)
	if err := AddAccount(cfg, "old", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.Global.Roots[0], "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if plan := PlanAccountFolder(cfg, "old", "new", false); plan.Conflict != FolderExists {
		t.Fatalf("fresh plan = %+v", plan)
	}
	plan := PlanAccountFolder(cfg, "old", "new", true)
	if plan.Conflict != "" || len(plan.Moves) != 1 || !plan.Moves[0].Done {
		t.Fatalf("resumed plan = %+v", plan)
	}
}

// AC4: paths the config keeps inside the moved folder follow it, and the
// clones' worktrees, inside and outside the clone, still work.
func TestRenameAccount_RelocatesPathsAndWorktrees(t *testing.T) {
	root, cfg := isolate(t)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	clone := folderAccount(t, cfg)
	oldDir := filepath.Join(cfg.Global.Roots[0], "old")

	// A clone of another account adopted inside the folder, written from ~.
	if err := AddAccount(cfg, "other", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	adopted := filepath.Join(oldDir, "stray", "tool")
	rel, err := filepath.Rel(root, adopted)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddRepo("other", "bob/tool", config.Repo{CloneFolder: "~" + string(filepath.Separator) + rel}); err != nil {
		t.Fatal(err)
	}
	makeClone(t, cfg, "other", "bob/tool", "https://bob@github.com/bob/tool.git")
	ignored := filepath.Join(oldDir, "ignored")
	cfg.Global.IgnoredClones = []string{ignored}

	gitRun(t, clone, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "first")
	inside := filepath.Join(clone, ".claude", "worktrees", "inside")
	outside := filepath.Join(root, "wt", "outside")
	gitRun(t, clone, "worktree", "add", "-q", "-b", "inside", inside)
	gitRun(t, clone, "worktree", "add", "-q", "-b", "outside", outside)

	if err := renameAccountInMemory(t, cfg, "old", "new"); err != nil {
		t.Fatal(err)
	}
	newDir := filepath.Join(cfg.Global.Roots[0], "new")
	if got := cfg.Sources["other"].Repos["bob/tool"].CloneFolder; !strings.HasPrefix(got, "~") || config.ExpandTilde(got) != filepath.Join(newDir, "stray", "tool") {
		t.Errorf("adopted clone folder = %q", got)
	}
	if !git.IsRepo(repoPath(cfg, "other", "bob/tool")) {
		t.Error("adopted clone lost")
	}
	if got := cfg.Global.IgnoredClones; len(got) != 1 || got[0] != filepath.Join(newDir, "ignored") {
		t.Errorf("ignored clones = %v", got)
	}

	moved := filepath.Join(newDir, "alice", "repo")
	list := gitRun(t, moved, "worktree", "list", "--porcelain")
	movedInside := filepath.Join(moved, ".claude", "worktrees", "inside")
	for _, want := range []string{movedInside, outside} {
		if !strings.Contains(list, filepath.ToSlash(want)) && !strings.Contains(list, want) {
			t.Errorf("worktree list lacks %s:\n%s", want, list)
		}
	}
	if strings.Contains(list, "prunable") {
		t.Errorf("worktrees left prunable:\n%s", list)
	}
	for _, wt := range []string{movedInside, outside} {
		gitRun(t, wt, "status", "--porcelain")
	}
}

// AC8: a rename that only changes letter case renames the folder.
func TestRenameAccount_CaseOnly(t *testing.T) {
	_, cfg := isolate(t)
	if err := AddAccount(cfg, "Old", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddRepo("Old", "alice/repo", config.Repo{}); err != nil {
		t.Fatal(err)
	}
	makeClone(t, cfg, "Old", "alice/repo", "https://alice@github.com/alice/repo.git")
	if err := renameAccountInMemory(t, cfg, "Old", "old"); err != nil {
		t.Fatal(err)
	}
	root := cfg.Global.Roots[0]
	if got := entryName(root, "old"); got != "old" {
		t.Fatalf("folder spelled %q after the rename", got)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 1 {
		t.Errorf("root holds %d entries, want only the renamed folder", len(entries))
	}
	if !git.IsRepo(repoPath(cfg, "old", "alice/repo")) {
		t.Fatal("clone lost")
	}
}

// AC7: a rename stopped after the folder moved finishes on retry, and the
// config named the clones where they were at every point.
func TestRenameAccount_ResumesAfterFolderMoved(t *testing.T) {
	_, cfg := isolate(t)
	clone := folderAccount(t, cfg)
	owner := testTransitionOwner(t.Context(), cfg)
	commit := owner.Commit
	owner.Commit = func(change func(*config.Config) error) (*config.Config, error) {
		if cfg.Accounts["old"].CredentialTransition != nil {
			return nil, errors.New("fixture: stopped before the save")
		}
		return commit(change)
	}
	report, err := RenameAccount(t.Context(), cfg, "old", "new", owner)
	if err != nil || !failedStep(report, StepSave, "") {
		t.Fatalf("rename = %+v (%v)", report, err)
	}
	moved := filepath.Join(cfg.Global.Roots[0], "new", "alice", "repo")
	if git.IsRepo(clone) || !git.IsRepo(moved) {
		t.Fatal("the folder did not move before the save")
	}
	reopened, err := cfg.Clone()
	if err != nil {
		t.Fatal(err)
	}
	if err := renameAccountInMemory(t, reopened, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if got := repoPath(reopened, "new", "alice/repo"); got != moved {
		t.Fatalf("clone resolves to %q, want %q", got, moved)
	}
}

// A re-link that named the moved clone by its whole path is dropped once
// the folder carries the new name.
func TestRenameAccount_DropsRedundantRelink(t *testing.T) {
	_, cfg := isolate(t)
	folderAccount(t, cfg)
	reserve := testTransitionOwner(t.Context(), cfg)
	commit := reserve.Commit
	reserve.Commit = func(change func(*config.Config) error) (*config.Config, error) {
		if cfg.Accounts["old"].CredentialTransition != nil {
			return nil, errors.New("fixture: stopped before the save")
		}
		return commit(change)
	}
	if _, err := RenameAccount(t.Context(), cfg, "old", "new", reserve); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(cfg.Global.Roots[0], "new", "alice", "repo")
	repo := cfg.Sources["old"].Repos["alice/repo"]
	repo.CloneFolder = moved // What reconcile's re-link writes.
	cfg.Sources["old"].Repos["alice/repo"] = repo
	if err := renameAccountInMemory(t, cfg, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Sources["new"].Repos["alice/repo"].CloneFolder; got != "" {
		t.Errorf("clone folder = %q, want the standard place", got)
	}
}

// AC7: a folder held by Git work refuses the move, keeps the config where
// the clones are, and a retry finishes once it is free.
func TestRenameAccount_BusyFolderRetries(t *testing.T) {
	_, cfg := isolate(t)
	clone := folderAccount(t, cfg)
	owner := testTransitionOwner(t.Context(), cfg)
	busy := true
	owner.Quiesce = func(_ context.Context, folder string) (func(), error) {
		if busy {
			return nil, ErrFolderBusy
		}
		return func() {}, nil
	}
	report, err := RenameAccount(t.Context(), cfg, "old", "new", owner)
	if err != nil || !failedStepCode(report, StepMove, FolderInUse) {
		t.Fatalf("rename = %+v (%v)", report, err)
	}
	if !git.IsRepo(clone) || repoPath(cfg, "old", "alice/repo") != clone {
		t.Fatal("clone moved or config changed its path")
	}
	busy = false
	report, err = RenameAccount(t.Context(), cfg, "old", "new", owner)
	if err != nil || !report.OK {
		t.Fatalf("retry = %+v (%v)", report, err)
	}
	if !git.IsRepo(repoPath(cfg, "new", "alice/repo")) {
		t.Fatal("clone lost after the retry")
	}
}

func TestMoveCode(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{&os.LinkError{Op: "rename", Err: syscall.EXDEV}, FolderOtherVolume},
		{&os.LinkError{Op: "rename", Err: syscall.ENOTEMPTY}, FolderExists},
		{ErrFolderBusy, FolderInUse},
		{errors.New("other"), FolderFailed},
	} {
		if got := moveCode(tc.err); got != tc.want {
			t.Errorf("moveCode(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestRelUnder(t *testing.T) {
	sep := string(filepath.Separator)
	dir := filepath.Join(sep+"root", "old")
	for _, tc := range []struct {
		path, rel string
		ok        bool
	}{
		{dir, ".", true},
		{filepath.Join(dir, "a", "b"), filepath.Join("a", "b"), true},
		{dir + "er", "", false},
		{filepath.Join(sep+"root", "other"), "", false},
	} {
		rel, ok := relUnder(dir, tc.path)
		if rel != tc.rel || ok != tc.ok {
			t.Errorf("relUnder(%q) = %q, %v; want %q, %v", tc.path, rel, ok, tc.rel, tc.ok)
		}
	}
}
