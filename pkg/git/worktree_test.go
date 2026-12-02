package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	oidA = "1111111111111111111111111111111111111111"
	oidB = "2222222222222222222222222222222222222222"
)

func TestParseWorktreeList(t *testing.T) {
	out := strings.Join([]string{
		"worktree /src/main",
		"HEAD " + oidA,
		"branch refs/heads/main",
		"",
		"worktree /src/feature",
		"HEAD " + oidA,
		"branch refs/heads/feat/x",
		"",
		"worktree /src/detached",
		"HEAD " + oidB,
		"detached",
		"",
		"worktree /src/locked",
		"HEAD " + oidB,
		"branch refs/heads/locked-no-reason",
		"locked",
		"",
		"worktree /src/locked-why",
		"HEAD " + oidB,
		"branch refs/heads/locked-reason",
		"locked moved to an external drive",
		"",
		"worktree /src/gone",
		"HEAD " + oidB,
		"detached",
		"prunable gitdir file points to non-existent location",
		"",
		`worktree "/src/odd\nname"`,
		"HEAD " + oidB,
		"branch refs/heads/odd",
		"",
		`worktree "/src/broken\q"`,
		"HEAD " + oidB,
		"detached",
		"",
	}, "\n")
	got, err := parseWorktreeList(out)
	if err != nil {
		t.Fatal(err)
	}
	p := func(s string) string { return filepath.Clean(filepath.FromSlash(s)) }
	want := []Worktree{
		{Path: p("/src/feature"), Branch: "feat/x"},
		{Path: p("/src/detached"), Detached: true},
		{Path: p("/src/locked"), Branch: "locked-no-reason", Locked: true},
		{Path: p("/src/locked-why"), Branch: "locked-reason", Locked: true},
		{Path: p("/src/gone"), Detached: true, Prunable: true},
		{Path: p("/src/odd\nname"), Branch: "odd"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parsed\n%+v\nwant\n%+v", got, want)
	}
	for _, w := range got {
		if strings.Contains(w.Path, "external drive") || strings.Contains(w.Branch, "external drive") {
			t.Errorf("a lock reason leaked into %+v", w)
		}
	}
}

func TestParseWorktreeListSkipsBareAndMain(t *testing.T) {
	out := "worktree /src/repo.git\nbare\n\nworktree /src/wt\nHEAD " + oidA + "\nbranch refs/heads/b\n"
	got, err := parseWorktreeList(out)
	if err != nil || len(got) != 1 || got[0].Branch != "b" {
		t.Fatalf("got %+v, %v; want the one linked worktree", got, err)
	}
	if got, err := parseWorktreeList("worktree /src/main\nHEAD " + oidA + "\nbranch refs/heads/main\n"); err != nil || len(got) != 0 {
		t.Errorf("a list with only the main worktree = %+v, %v", got, err)
	}
}

func TestParseWorktreeListMalformed(t *testing.T) {
	for _, out := range []string{"HEAD " + oidA + "\n", "worktree /a\nHEAD not-an-id\n"} {
		if _, err := parseWorktreeList(out); !errors.Is(err, errMalformedWorktreeList) {
			t.Errorf("%q: err = %v, want malformed", out, err)
		}
	}
}

// A clone without a worktrees folder in its git directory costs no git
// process, and neither does a linked worktree or a folder that is no clone.
func TestLinkedWorktreesWithoutWorktreesFolderRunsNoGit(t *testing.T) {
	clone, _ := initTestRepo(t)
	plain := t.TempDir()
	counter := &countingRunner{inner: Default}
	SetRunnerForTest(t, counter)
	for _, dir := range []string{clone, plain, filepath.Join(plain, "missing")} {
		list, err := LinkedWorktrees(context.Background(), dir)
		if err != nil || list != nil {
			t.Errorf("%s: %+v, %v; want nothing", dir, list, err)
		}
	}
	if n := counter.n.Load(); n != 0 {
		t.Errorf("started %d git processes, want none", n)
	}

	// Positive control: with a worktree the listing runs git once.
	wt := filepath.Join(filepath.Dir(clone), "wt-one")
	runGit(t, clone, "worktree", "add", "-q", "-b", "one", wt)
	if !HasLinkedWorktrees(clone) {
		t.Fatal("a clone with a worktree reports none")
	}
	if HasLinkedWorktrees(wt) {
		t.Error("a linked worktree reports worktrees of its own")
	}
	before := counter.n.Load()
	if _, err := LinkedWorktrees(context.Background(), wt); err != nil {
		t.Fatal(err)
	}
	if counter.n.Load() != before {
		t.Error("listing from a linked worktree started git")
	}
	list, err := LinkedWorktrees(context.Background(), clone)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if counter.n.Load() != before+1 {
		t.Errorf("started %d git processes, want one", counter.n.Load()-before)
	}
}

func TestLinkedWorktreesRealGit(t *testing.T) {
	clone, _ := initTestRepo(t)
	base := filepath.Dir(clone)
	feature := filepath.Join(base, "wt-feature")
	detached := filepath.Join(base, "wt-detached")
	gone := filepath.Join(base, "wt-gone")
	runGit(t, clone, "worktree", "add", "-q", "-b", "feature", feature)
	runGit(t, clone, "worktree", "add", "-q", "--detach", detached)
	runGit(t, clone, "worktree", "add", "-q", "-b", "gone", gone)
	runGit(t, clone, "worktree", "lock", detached)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	list, err := LinkedWorktrees(context.Background(), clone)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("list = %+v, want three worktrees", list)
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		r, _ := filepath.EvalSymlinks(filepath.Dir(p))
		return filepath.Join(r, filepath.Base(p))
	}
	byPath := map[string]Worktree{}
	for _, w := range list {
		byPath[real(w.Path)] = w
	}
	if w := byPath[real(feature)]; w.Branch != "feature" || w.Detached || w.Prunable {
		t.Errorf("feature = %+v", w)
	}
	if w := byPath[real(detached)]; !w.Detached || w.Branch != "" || !w.Locked {
		t.Errorf("detached = %+v", w)
	}
	if w := byPath[real(gone)]; w.Branch != "gone" || !FolderMissing(w.Path) {
		t.Errorf("gone = %+v, missing %v", w, FolderMissing(w.Path))
	}
	if FolderMissing(feature) {
		t.Error("a present folder reads as missing")
	}
}
