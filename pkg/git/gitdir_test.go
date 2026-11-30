package git

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGitDir(t *testing.T) {
	root := t.TempDir()
	plain := filepath.Join(root, "plain")
	if err := os.MkdirAll(filepath.Join(plain, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(root, "rel")
	abs := filepath.Join(root, "abs")
	bad := filepath.Join(root, "bad")
	empty := filepath.Join(root, "empty")
	for _, d := range []string{rel, abs, bad, empty} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(rel, ".git"), "gitdir: ../plain/.git/worktrees/rel\n")
	writeFile(t, filepath.Join(abs, ".git"), "gitdir: "+filepath.Join(root, "elsewhere")+"\n")
	writeFile(t, filepath.Join(bad, ".git"), "nonsense\n")
	writeFile(t, filepath.Join(empty, ".git"), "gitdir: \n")

	for name, tc := range map[string]struct {
		path, want string
		invalid    bool
	}{
		"folder":        {plain, filepath.Join(plain, ".git"), false},
		"relative link": {rel, filepath.Join(plain, ".git", "worktrees", "rel"), false},
		"absolute link": {abs, filepath.Join(root, "elsewhere"), false},
		"bad link":      {bad, "", true},
		"empty link":    {empty, "", true},
	} {
		got, err := gitDir(tc.path)
		if tc.invalid {
			if err == nil || err.Error() != "invalid Git directory" {
				t.Errorf("%s: gitDir = %q, %v; want invalid Git directory", name, got, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%s: gitDir = %q, %v; want %q", name, got, err, tc.want)
		}
	}
	if _, err := gitDir(filepath.Join(root, "missing")); !os.IsNotExist(err) {
		t.Errorf("gitDir(missing) error = %v, want not exist", err)
	}
}

func TestCommonDir(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if content != "-" {
			writeFile(t, filepath.Join(dir, "commondir"), content)
		}
		return dir
	}
	relative := write("relative", "../..\n")
	absolute := write("absolute", filepath.Join(root, "shared")+"\n")
	absent := write("absent", "-")
	empty := write("empty", "  \n")

	for name, tc := range map[string]struct {
		dir, want string
		fails     bool
	}{
		"relative": {relative, filepath.Dir(root), false},
		"absolute": {absolute, filepath.Join(root, "shared"), false},
		"absent":   {absent, absent, false},
		"empty":    {empty, "", true},
	} {
		got, err := commonDir(tc.dir)
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("%s: commonDir = %q, %v; want %q (fails %v)", name, got, err, tc.want, tc.fails)
		}
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		unreadable := write("unreadable", "../..\n")
		link := filepath.Join(unreadable, "commondir")
		if err := os.Chmod(link, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(link, 0o644) })
		if got, err := commonDir(unreadable); err == nil {
			t.Errorf("commonDir(unreadable) = %q, want an error", got)
		}
	}
}

// worktreeMainBefore is WorktreeMain as it was before it used gitDir and
// linkedCommonDir: the refactor must give the same answer everywhere.
func worktreeMainBefore(path string) string {
	data, err := os.ReadFile(filepath.Join(path, ".git"))
	if err != nil {
		return ""
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok || gitDir == "" {
		return ""
	}
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(path, gitDir)
	}
	data, err = os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return ""
	}
	common := strings.TrimSpace(string(data))
	if common == "" {
		return ""
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}
	common = filepath.Clean(common)
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common)
	}
	return common
}

func TestWorktreeMain_SameAsBefore(t *testing.T) {
	clone, bare := initTestRepo(t)
	root := filepath.Dir(clone)
	tree := filepath.Join(root, "tree")
	runGit(t, clone, "worktree", "add", "-q", "-b", "feature", tree)

	// A worktree of a bare repository: its common dir is the bare folder.
	bareTree := filepath.Join(root, "bare-tree")
	runGit(t, bare, "worktree", "add", "-q", "-b", "other", bareTree)

	mk := func(name, pointer string, commondir *string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, ".git"), pointer)
		if commondir != nil {
			admin := filepath.Join(root, name+"-admin")
			if err := os.MkdirAll(admin, 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(admin, "commondir"), *commondir)
		}
		return dir
	}
	str := func(s string) *string { return &s }
	paths := map[string]string{
		"main clone":        clone,
		"bare repo":         bare,
		"linked worktree":   tree,
		"bare worktree":     bareTree,
		"plain folder":      t.TempDir(),
		"missing":           filepath.Join(root, "missing"),
		"relative common":   mk("relc", "gitdir: ../relc-admin\n", str("../clone/.git\n")),
		"absolute common":   mk("absc", "gitdir: "+filepath.Join(root, "absc-admin")+"\n", str(filepath.Join(clone, ".git")+"\n")),
		"no commondir":      mk("noc", "gitdir: "+filepath.Join(clone, ".git")+"\n", nil),
		"empty commondir":   mk("emptyc", "gitdir: ../emptyc-admin\n", str("\n")),
		"not a pointer":     mk("junk", "junk\n", nil),
		"empty pointer":     mk("emptyp", "gitdir: \n", nil),
		"pointer to a file": mk("tofile", "gitdir: ../tofile/.git\n", nil),
	}
	for name, path := range paths {
		if got, want := WorktreeMain(path), worktreeMainBefore(path); got != want {
			t.Errorf("%s: WorktreeMain = %q, before = %q", name, got, want)
		}
	}
	if WorktreeMain(tree) == "" || WorktreeMain(bareTree) == "" || WorktreeMain(paths["no commondir"]) != "" {
		t.Error("the fixtures lost their positive and negative controls")
	}
}

// TestHasLockFile finds each lock git takes, in a clone's own git directory
// and, for a linked worktree, in the common directory it shares.
func TestHasLockFile(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main")
	common := filepath.Join(main, ".git")
	wtDir := filepath.Join(common, "worktrees", "wt")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(wtDir, "commondir"), "../..\n")
	linked := filepath.Join(root, "wt")
	if err := os.MkdirAll(linked, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+wtDir+"\n")

	check := func(path string, want bool) {
		t.Helper()
		got, err := HasLockFile(path)
		if err != nil || got != want {
			t.Errorf("HasLockFile(%s) = %v, %v; want %v", filepath.Base(path), got, err, want)
		}
	}
	check(main, false)
	check(linked, false)
	for _, tc := range []struct {
		dir, name string
		main, wt  bool
	}{
		{common, "index.lock", true, false}, // the main worktree's index only
		{wtDir, "index.lock", false, true},
		{wtDir, "HEAD.lock", false, true},
		{common, "packed-refs.lock", true, true}, // shared by every worktree
		{common, "config.lock", true, true},
		{common, "shallow.lock", true, true},
	} {
		lock := filepath.Join(tc.dir, tc.name)
		writeFile(t, lock, "")
		check(main, tc.main)
		check(linked, tc.wt)
		if err := os.Remove(lock); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := HasLockFile(filepath.Join(root, "missing")); err == nil {
		t.Error("HasLockFile of a folder without a clone returned no error")
	}
}
