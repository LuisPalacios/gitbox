package ops

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
)

// tidyAccount adds account acct with a source keyed like it and returns
// the account folder in the default root.
func tidyAccount(t *testing.T, cfg *config.Config) string {
	t.Helper()
	if err := AddAccount(cfg, "acct", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	// The root is online.
	if err := os.MkdirAll(cfg.Global.Roots[0], 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(cfg.Global.Roots[0], "acct")
}

// adoptAt tracks repoKey of acct at path, as an adoption from elsewhere
// writes it, and creates the clone there.
func adoptAt(t *testing.T, cfg *config.Config, repoKey, path string, repo config.Repo) string {
	t.Helper()
	repo.CloneFolder = path
	if err := cfg.AddRepo("acct", repoKey, repo); err != nil {
		t.Fatal(err)
	}
	return makeClone(t, cfg, "acct", repoKey, "https://alice@github.com/"+repoKey+".git")
}

func TestOutsideFolder_Qualification(t *testing.T) {
	root, cfg := isolate(t)
	folder := tidyAccount(t, cfg)

	// Inside the folder: the standard place and a custom org folder.
	if err := cfg.AddRepo("acct", "alice/inside", config.Repo{}); err != nil {
		t.Fatal(err)
	}
	makeClone(t, cfg, "acct", "alice/inside", "https://alice@github.com/alice/inside.git")
	if err := cfg.AddRepo("acct", "alice/renamed", config.Repo{IdFolder: "mine"}); err != nil {
		t.Fatal(err)
	}
	makeClone(t, cfg, "acct", "alice/renamed", "https://alice@github.com/alice/renamed.git")

	// Outside: an absolute clone folder.
	adoptAt(t, cfg, "alice/abs", filepath.Join(root, "elsewhere", "abs"), config.Repo{})

	// A custom root: in its own account folder it stays; outside it, it
	// moves into that root.
	second := filepath.Join(root, "second")
	cfg.Global.Roots = append(cfg.Global.Roots, second)
	if err := cfg.AddRepo("acct", "alice/pinned", config.Repo{Root: second}); err != nil {
		t.Fatal(err)
	}
	makeClone(t, cfg, "acct", "alice/pinned", "https://alice@github.com/alice/pinned.git")
	adoptAt(t, cfg, "alice/pinnedout", filepath.Join(root, "elsewhere", "pinnedout"), config.Repo{Root: second})

	// A container outside the folder, and a clone nested in it.
	container := adoptAt(t, cfg, "alice/container", filepath.Join(root, "elsewhere", "container"), config.Repo{Container: true})
	adoptAt(t, cfg, "alice/nested", filepath.Join(container, "nested"), config.Repo{})

	// An offline root, and a clone that is not on disk.
	if err := cfg.AddRepo("acct", "alice/offline", config.Repo{Root: filepath.Join(root, "unplugged"), CloneFolder: "../x/offline"}); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddRepo("acct", "alice/missing", config.Repo{CloneFolder: filepath.Join(root, "elsewhere", "missing")}); err != nil {
		t.Fatal(err)
	}

	got := OutsideFolder(cfg)
	slices.Sort(got)
	want := []string{"acct/alice/abs", "acct/alice/pinnedout"}
	if !slices.Equal(got, want) {
		t.Fatalf("OutsideFolder = %v, want %v", got, want)
	}
	plan := map[string]CloneTidy{}
	for _, c := range PlanCloneTidy(cfg, "acct", nil) {
		plan[c.Repo] = c
	}
	if len(plan) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if c := plan["alice/abs"]; c.To != filepath.Join(folder, "alice", "abs") || c.Reason != "" {
		t.Errorf("abs = %+v", c)
	}
	if c := plan["alice/pinnedout"]; c.To != filepath.Join(second, "acct", "alice", "pinnedout") || c.Reason != "" {
		t.Errorf("pinnedout = %+v", c)
	}
	if only := PlanCloneTidy(cfg, "acct", []string{"acct/alice/pinnedout"}); len(only) != 1 || only[0].Repo != "alice/pinnedout" {
		t.Errorf("narrowed plan = %+v", only)
	}
	if other := PlanCloneTidy(cfg, "someone", nil); len(other) != 0 {
		t.Errorf("another account's plan = %+v", other)
	}

	// Account check counts the same clones and lists the folder in each
	// root that holds it.
	loc := AccountLocations(cfg, "acct")
	if loc.Inside != 3 || loc.Outside != 2 || loc.Blocked != 0 || loc.Stay != 2 || loc.Missing != 2 {
		t.Errorf("locations = %+v, want 3 inside, 2 outside, 2 staying, 2 missing", loc)
	}
	wantFolders := []AccountFolderState{{Path: folder, Exists: true}, {Path: filepath.Join(second, "acct"), Exists: true}}
	if !slices.Equal(loc.Folders, wantFolders) {
		t.Errorf("folders = %+v, want %+v", loc.Folders, wantFolders)
	}
}

// Account check of an account without clones names its folder in its own
// root, missing, and counts nothing.
func TestAccountLocations_NoClones(t *testing.T) {
	_, cfg := isolate(t)
	folder := tidyAccount(t, cfg)
	loc := AccountLocations(cfg, "acct")
	want := AccountLocation{Folders: []AccountFolderState{{Path: folder, Exists: false}}}
	if !slices.Equal(loc.Folders, want.Folders) || loc.Inside+loc.Outside+loc.Blocked+loc.Stay+loc.Missing != 0 {
		t.Errorf("locations = %+v, want %+v", loc, want)
	}
}

// AC11, AC12: tidying moves a clone with its worktrees into the standard
// layout, drops its override and the folders left empty, and keeps a
// folder that still holds something.
func TestTidyClones_MovesWithWorktrees(t *testing.T) {
	root, cfg := isolate(t)
	folder := tidyAccount(t, cfg)
	keep := filepath.Join(root, "git", "projects", "kept")
	from := filepath.Join(keep, "deep", "repo")
	clone := adoptAt(t, cfg, "alice/repo", from, config.Repo{IdFolder: "ignored"})
	if err := os.WriteFile(filepath.Join(keep, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, clone, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "first")
	inside := filepath.Join(clone, ".worktrees", "inside")
	outside := filepath.Join(root, "wt", "outside")
	gitRun(t, clone, "worktree", "add", "-q", "-b", "inside", inside)
	gitRun(t, clone, "worktree", "add", "-q", "-b", "outside", outside)

	results := TidyClones(t.Context(), cfg, "acct", nil, testTransitionOwner(t.Context(), cfg))
	if len(results) != 1 || results[0].Code != "" || results[0].Repo != "alice/repo" {
		t.Fatalf("results = %+v", results)
	}
	dest := filepath.Join(folder, "alice", "repo")
	if repo := cfg.Sources["acct"].Repos["alice/repo"]; repo.CloneFolder != "" || repo.IdFolder != "" || repo.Root != "" {
		t.Errorf("override kept: %+v", repo)
	}
	if got := repoPath(cfg, "acct", "alice/repo"); got != dest || !git.IsRepo(got) {
		t.Fatalf("clone resolves to %q", got)
	}
	if _, err := os.Stat(filepath.Join(keep, "deep")); !os.IsNotExist(err) {
		t.Errorf("emptied parent survived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(keep, "notes.txt")); err != nil {
		t.Errorf("non-empty parent removed: %v", err)
	}
	list := gitRun(t, dest, "worktree", "list", "--porcelain")
	for _, want := range []string{filepath.Join(dest, ".worktrees", "inside"), outside} {
		if !strings.Contains(list, filepath.ToSlash(want)) && !strings.Contains(list, want) {
			t.Errorf("worktree list lacks %s:\n%s", want, list)
		}
	}
	if strings.Contains(list, "prunable") {
		t.Errorf("worktrees left prunable:\n%s", list)
	}
	for _, wt := range []string{filepath.Join(dest, ".worktrees", "inside"), outside} {
		gitRun(t, wt, "status", "--porcelain")
	}
	if got := OutsideFolder(cfg); len(got) != 0 {
		t.Errorf("still outside: %v", got)
	}
}

// AC11: a clone whose destination exists cannot move, and nothing changes.
func TestTidyClones_RefusesExistingDestination(t *testing.T) {
	root, cfg := isolate(t)
	folder := tidyAccount(t, cfg)
	from := filepath.Join(root, "elsewhere", "repo")
	adoptAt(t, cfg, "alice/repo", from, config.Repo{})
	dest := filepath.Join(folder, "alice", "repo")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	plan := PlanCloneTidy(cfg, "acct", nil)
	if len(plan) != 1 || plan[0].Reason != FolderExists {
		t.Fatalf("plan = %+v", plan)
	}
	results := TidyClones(t.Context(), cfg, "acct", []string{"acct/alice/repo"}, testTransitionOwner(t.Context(), cfg))
	if len(results) != 1 || results[0].Code != FolderExists {
		t.Fatalf("results = %+v", results)
	}
	if got := cfg.Sources["acct"].Repos["alice/repo"].CloneFolder; got != from || !git.IsRepo(from) {
		t.Errorf("clone changed: folder %q", got)
	}
}

// Another tracked clone that resolves to the destination refuses the move.
func TestPlanCloneTidy_DestinationTracked(t *testing.T) {
	root, cfg := isolate(t)
	tidyAccount(t, cfg)
	adoptAt(t, cfg, "alice/repo", filepath.Join(root, "elsewhere", "repo"), config.Repo{})
	if err := AddAccount(cfg, "other", testAccount("gcm")); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddRepo("other", "bob/repo", config.Repo{CloneFolder: filepath.Join(cfg.Global.Roots[0], "acct", "alice", "repo")}); err != nil {
		t.Fatal(err)
	}
	if plan := PlanCloneTidy(cfg, "acct", nil); len(plan) != 1 || plan[0].Reason != FolderExists {
		t.Fatalf("plan = %+v", plan)
	}
	// Account check counts it apart: it is outside but cannot move now.
	if loc := AccountLocations(cfg, "acct"); loc.Outside != 0 || loc.Blocked != 1 {
		t.Errorf("locations = %+v, want 0 movable and 1 blocked", loc)
	}
}

// A move that finished before its save is finished by the next attempt.
func TestTidyClones_ResumesAfterMove(t *testing.T) {
	root, cfg := isolate(t)
	folder := tidyAccount(t, cfg)
	from := filepath.Join(root, "elsewhere", "repo")
	adoptAt(t, cfg, "alice/repo", from, config.Repo{})
	dest := filepath.Join(folder, "alice", "repo")
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, dest); err != nil {
		t.Fatal(err)
	}
	results := TidyClones(t.Context(), cfg, "acct", []string{"acct/alice/repo"}, testTransitionOwner(t.Context(), cfg))
	if len(results) != 1 || results[0].Code != "" {
		t.Fatalf("results = %+v", results)
	}
	if got := repoPath(cfg, "acct", "alice/repo"); got != dest {
		t.Errorf("clone resolves to %q", got)
	}
}

// A clone of another account, or one that does not exist, is refused.
func TestTidyClones_UnknownClone(t *testing.T) {
	_, cfg := isolate(t)
	tidyAccount(t, cfg)
	results := TidyClones(t.Context(), cfg, "acct", []string{"acct/alice/none", "other/bob/repo"}, testTransitionOwner(t.Context(), cfg))
	if len(results) != 2 || results[0].Code != FolderUnavailable || results[1].Code != FolderUnavailable {
		t.Fatalf("results = %+v", results)
	}
}

func TestRemoveEmptyParents_StopsAtRootAndHome(t *testing.T) {
	root, cfg := isolate(t)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	deep := filepath.Join(cfg.Global.Roots[0], "a", "b", "c")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	removeEmptyParents(cfg, deep, filepath.Join(root, "elsewhere"))
	if _, err := os.Stat(filepath.Join(cfg.Global.Roots[0], "a")); !os.IsNotExist(err) {
		t.Errorf("empty folders survived: %v", err)
	}
	if _, err := os.Stat(cfg.Global.Roots[0]); err != nil {
		t.Errorf("clone root removed: %v", err)
	}
	outside := filepath.Join(root, "x", "y")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	removeEmptyParents(cfg, outside, filepath.Join(root, "elsewhere"))
	if _, err := os.Stat(root); err != nil {
		t.Errorf("home removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "x")); !os.IsNotExist(err) {
		t.Errorf("empty folder below home survived: %v", err)
	}
}
