package git

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// initTestRepo creates a bare git repo with one commit, then clones it.
// Returns (clonePath, barePath).
func initTestRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()

	// Create a bare repo to act as "remote".
	barePath := filepath.Join(dir, "remote.git")
	runGit(t, dir, "init", "--bare", barePath)

	// Clone it to get a working copy.
	clonePath := filepath.Join(dir, "clone")
	runGit(t, dir, "clone", barePath, clonePath)

	// Configure user for commits.
	runGit(t, clonePath, "config", "user.name", "Test")
	runGit(t, clonePath, "config", "user.email", "test@test.com")

	// Create initial commit so we have a branch.
	writeFile(t, filepath.Join(clonePath, "README.md"), "# test\n")
	runGit(t, clonePath, "add", "README.md")
	runGit(t, clonePath, "commit", "-m", "initial")
	runGit(t, clonePath, "push", "origin", "master")

	return clonePath, barePath
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestIsRepo(t *testing.T) {
	clonePath, barePath := initTestRepo(t)

	if !IsRepo(clonePath) {
		t.Error("clone path should be a repo")
	}
	if !IsRepo(barePath) {
		t.Error("bare path should be a repo")
	}
	if IsRepo(t.TempDir()) {
		t.Error("random dir should not be a repo")
	}
}

func TestStatusClean(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	st, err := StatusContext(context.Background(), clonePath)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Branch != "master" {
		t.Errorf("branch = %q, want master", st.Branch)
	}
	if st.Modified != 0 || st.Untracked != 0 || st.Conflicts != 0 {
		t.Errorf("expected clean status, got modified=%d untracked=%d conflicts=%d",
			st.Modified, st.Untracked, st.Conflicts)
	}
	if st.Ahead != 0 || st.Behind != 0 {
		t.Errorf("expected 0 ahead/behind, got %d/%d", st.Ahead, st.Behind)
	}
}

func TestStatusDirty(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// Modify a tracked file.
	writeFile(t, filepath.Join(clonePath, "README.md"), "# changed\n")
	// Add an untracked file.
	writeFile(t, filepath.Join(clonePath, "new.txt"), "new\n")

	st, err := StatusContext(context.Background(), clonePath)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Modified == 0 {
		t.Error("expected modified > 0")
	}
	if st.Untracked == 0 {
		t.Error("expected untracked > 0")
	}
}

func TestStatus_ReadOnlyIndex(t *testing.T) {
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, value)
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")

	checks := []struct {
		name string
		read func(*testing.T, string)
	}{
		{"Status", func(t *testing.T, dir string) {
			t.Helper()
			got, err := StatusContext(context.Background(), dir)
			want := RepoStatus{Branch: "main", Head: got.Head, Modified: 1, Changed: 1, Untracked: 1}
			if err != nil || got != want || !isObjectID(got.Head) {
				t.Fatalf("Status = %+v, %v; want %+v", got, err, want)
			}
		}},
		{"DetailedStatus", func(t *testing.T, dir string) {
			t.Helper()
			branch, ahead, behind, changed, untracked, err := DetailedStatus(dir)
			if err != nil || branch != "main" || ahead != 0 || behind != 0 ||
				!slices.Equal(changed, []FileChange{{Kind: "modified", Path: "dirty.txt"}}) ||
				!slices.Equal(untracked, []string{"untracked.txt"}) {
				t.Fatalf("DetailedStatus = %q, %d, %d, %v, %v, %v", branch, ahead, behind, changed, untracked, err)
			}
		}},
	}
	for _, check := range checks {
		for _, locked := range []bool{false, true} {
			name := check.name + "/unlocked"
			if locked {
				name = check.name + "/locked"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				runGit(t, dir, "init", "--initial-branch=main")
				writeFile(t, filepath.Join(dir, "clean.txt"), "unchanged\n")
				writeFile(t, filepath.Join(dir, "dirty.txt"), "original\n")
				runGit(t, dir, "add", ".")
				runGit(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "initial")
				writeFile(t, filepath.Join(dir, "dirty.txt"), "modified\n")
				writeFile(t, filepath.Join(dir, "untracked.txt"), "untracked\n")
				// I change only the clean file's timestamp so ordinary status refreshes its index entry.
				stamp := time.Unix(1700000000, 0)
				if err := os.Chtimes(filepath.Join(dir, "clean.txt"), stamp, stamp); err != nil {
					t.Fatal(err)
				}
				index := filepath.Join(dir, ".git", "index")
				if err := os.Chtimes(index, stamp, stamp); err != nil {
					t.Fatal(err)
				}
				before, err := os.ReadFile(index)
				if err != nil {
					t.Fatal(err)
				}
				infoBefore, err := os.Stat(index)
				if err != nil {
					t.Fatal(err)
				}
				lock := index + ".lock"
				if locked {
					writeFile(t, lock, "another operation\n")
				}
				check.read(t, dir)
				after, err := os.ReadFile(index)
				if err != nil {
					t.Fatal(err)
				}
				infoAfter, err := os.Stat(index)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(before, after) || !infoBefore.ModTime().Equal(infoAfter.ModTime()) {
					t.Fatal("status read refreshed the index")
				}
				if locked {
					contents, err := os.ReadFile(lock)
					if err != nil || string(contents) != "another operation\n" {
						t.Fatalf("status read changed the existing lock: %q, %v", contents, err)
					}
				} else {
					if _, err := os.Stat(lock); !os.IsNotExist(err) {
						t.Fatalf("status read left an index lock: %v", err)
					}
					if _, err := output(dir, "status", "--porcelain=v2", "--branch"); err != nil {
						t.Fatal(err)
					}
					refreshed, err := os.ReadFile(index)
					if err != nil || bytes.Equal(before, refreshed) {
						t.Fatalf("fixture must refresh the index with ordinary git status: %v", err)
					}
				}
			})
		}
	}
}

func TestStatusAheadBehind(t *testing.T) {
	clonePath, barePath := initTestRepo(t)

	// Create a commit locally (ahead).
	writeFile(t, filepath.Join(clonePath, "local.txt"), "local\n")
	runGit(t, clonePath, "add", "local.txt")
	runGit(t, clonePath, "commit", "-m", "local commit")

	st, err := StatusContext(context.Background(), clonePath)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Ahead != 1 {
		t.Errorf("ahead = %d, want 1", st.Ahead)
	}

	// Push it, then create a commit in a second clone (behind).
	runGit(t, clonePath, "push", "origin", "master")

	dir := t.TempDir()
	clone2 := filepath.Join(dir, "clone2")
	runGit(t, dir, "clone", barePath, clone2)
	runGit(t, clone2, "config", "user.name", "Test")
	runGit(t, clone2, "config", "user.email", "test@test.com")

	// Push a new commit from clone2.
	writeFile(t, filepath.Join(clone2, "remote.txt"), "remote\n")
	runGit(t, clone2, "add", "remote.txt")
	runGit(t, clone2, "commit", "-m", "remote commit")
	runGit(t, clone2, "push", "origin", "master")

	// Fetch in original clone — now it should be behind.
	runGit(t, clonePath, "fetch", "--all")
	st2, err := StatusContext(context.Background(), clonePath)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st2.Behind != 1 {
		t.Errorf("behind = %d, want 1", st2.Behind)
	}
}

func TestCloneWithProgress(t *testing.T) {
	_, barePath := initTestRepo(t)

	dest := filepath.Join(t.TempDir(), "new-clone")
	err := CloneWithProgress(context.Background(), barePath, dest, CloneOpts{}, func(CloneProgress) {})
	if err != nil {
		t.Fatalf("CloneWithProgress: %v", err)
	}
	if !IsRepo(dest) {
		t.Error("cloned path should be a repo")
	}
}

func TestRemoteURL(t *testing.T) {
	clonePath, barePath := initTestRepo(t)

	url, err := RemoteURL(clonePath)
	if err != nil {
		t.Fatalf("RemoteURL: %v", err)
	}
	// The URL should match the bare repo path.
	if url != barePath {
		t.Errorf("remote url = %q, want %q", url, barePath)
	}
}

func TestConfigSetSnapshot(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	if err := ConfigSet(clonePath, "user.name", "New Name"); err != nil {
		t.Fatalf("ConfigSet: %v", err)
	}
	snapshot, err := ReadConfigSnapshot(clonePath)
	if err != nil {
		t.Fatalf("ReadConfigSnapshot: %v", err)
	}
	if val := snapshot.Get("user.name"); val != "New Name" {
		t.Errorf("config user.name = %q, want New Name", val)
	}
}

func TestCredentialUsernames(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// No credential.*.username keys set → expect nil.
	if names := CredentialUsernames(clonePath); len(names) != 0 {
		t.Errorf("expected no usernames, got %v", names)
	}

	// Set one credential.<url>.username and one unrelated credential.<url>.* key.
	if err := ConfigSet(clonePath, "credential.https://example.com.username", "user-a"); err != nil {
		t.Fatalf("ConfigSet: %v", err)
	}
	if err := ConfigSet(clonePath, "credential.https://example.com.helper", "manager"); err != nil {
		t.Fatalf("ConfigSet: %v", err)
	}
	if err := ConfigSet(clonePath, "credential.https://other.example.com.username", "user-b"); err != nil {
		t.Fatalf("ConfigSet: %v", err)
	}

	names := CredentialUsernames(clonePath)
	if len(names) != 2 {
		t.Fatalf("expected 2 usernames, got %d: %v", len(names), names)
	}
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	if !seen["user-a"] || !seen["user-b"] {
		t.Errorf("expected user-a and user-b, got %v", names)
	}
}

func TestCurrentBranch(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	branch, err := CurrentBranch(clonePath)
	if err != nil {
		t.Fatalf("CurrentBranch: %v", err)
	}
	if branch != "master" {
		t.Errorf("branch = %q, want master", branch)
	}
}

// ─── Sweep tests ──────────────────────────────────────────────

func TestDefaultBranch(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// initTestRepo uses "master" as default.
	branch, err := DefaultBranch(clonePath)
	if err != nil {
		t.Fatalf("DefaultBranch: %v", err)
	}
	if branch != "master" {
		t.Errorf("DefaultBranch = %q, want master", branch)
	}
	runGit(t, clonePath, "branch", "release/stable")
	runGit(t, clonePath, "update-ref", "refs/remotes/origin/release/stable", "HEAD")
	runGit(t, clonePath, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/release/stable")
	branch, err = DefaultBranch(clonePath)
	if err != nil || branch != "release/stable" {
		t.Fatalf("default branch with slash = %q, %v", branch, err)
	}
	result, err := SweepBranches(clonePath)
	if err != nil || len(result.Tips) != 0 {
		t.Fatalf("default or current branch appeared in preview: %+v, %v", result, err)
	}

}

func TestSweepBranches_Merged(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// Create a feature branch, add a commit, merge it back to master.
	runGit(t, clonePath, "checkout", "-b", "feature-x")
	writeFile(t, filepath.Join(clonePath, "feature.txt"), "feat\n")
	runGit(t, clonePath, "add", "feature.txt")
	runGit(t, clonePath, "commit", "-m", "feature work")
	runGit(t, clonePath, "checkout", "master")
	runGit(t, clonePath, "merge", "feature-x", "--no-ff", "-m", "merge feature-x")

	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}
	if len(result.Merged) != 1 || result.Merged[0] != "feature-x" {
		t.Errorf("Merged = %v, want [feature-x]", result.Merged)
	}
	if len(result.Gone) != 0 {
		t.Errorf("Gone = %v, want []", result.Gone)
	}
}

func TestSweepBranches_Gone(t *testing.T) {
	clonePath, barePath := initTestRepo(t)

	// Create a branch, push it, then delete it on the remote.
	runGit(t, clonePath, "checkout", "-b", "old-branch")
	writeFile(t, filepath.Join(clonePath, "old.txt"), "old\n")
	runGit(t, clonePath, "add", "old.txt")
	runGit(t, clonePath, "commit", "-m", "old branch work")
	runGit(t, clonePath, "push", "-u", "origin", "old-branch")
	runGit(t, clonePath, "checkout", "master")

	// Delete the branch on the bare remote.
	runGit(t, barePath, "branch", "-D", "old-branch")

	// Fetch with prune so the tracking ref is gone.
	runGit(t, clonePath, "fetch", "--prune")

	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}
	if len(result.Gone) != 1 || result.Gone[0] != "old-branch" {
		t.Errorf("Gone = %v, want [old-branch]", result.Gone)
	}
	deleted, skipped, errs := DeletePreviewedBranches(clonePath, result)
	if len(deleted) != 0 || len(errs) != 0 || !slices.Equal(skipped, []string{"old-branch"}) {
		t.Fatalf("gone branch: deleted=%v skipped=%v errors=%v", deleted, skipped, errs)
	}
	runGit(t, clonePath, "show-ref", "--verify", "refs/heads/old-branch")
}

func TestSweepBranches_ProtectsCurrentAndDefault(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// We're on master (which is also default). It should never appear.
	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}
	for _, b := range result.Merged {
		if b == "master" {
			t.Error("master should not be in Merged")
		}
	}
	for _, b := range result.Gone {
		if b == "master" {
			t.Error("master should not be in Gone")
		}
	}
}

func TestDeleteStaleBranches(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// Create and merge two feature branches.
	for _, name := range []string{"feat-a", "feat-b"} {
		runGit(t, clonePath, "checkout", "-b", name)
		writeFile(t, filepath.Join(clonePath, name+".txt"), name+"\n")
		runGit(t, clonePath, "add", name+".txt")
		runGit(t, clonePath, "commit", "-m", "work on "+name)
		runGit(t, clonePath, "checkout", "master")
		runGit(t, clonePath, "merge", name, "--no-ff", "-m", "merge "+name)
	}

	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}
	if len(result.Merged) != 2 {
		t.Fatalf("expected 2 merged, got %d: %v", len(result.Merged), result.Merged)
	}

	deleted, errs := DeleteStaleBranches(clonePath, result)
	if len(errs) > 0 {
		t.Fatalf("DeleteStaleBranches errors: %v", errs)
	}
	if len(deleted) != 2 {
		t.Errorf("deleted = %v, want 2 branches", deleted)
	}

	// Verify branches no longer exist.
	for _, name := range []string{"feat-a", "feat-b"} {
		cmd := exec.Command("git", "rev-parse", "--verify", "refs/heads/"+name)
		cmd.Dir = clonePath
		if err := cmd.Run(); err == nil {
			t.Errorf("branch %s should have been deleted", name)
		}
	}
	t.Run("changed and protected branches survive", func(t *testing.T) {
		for _, name := range []string{"moved", "in-use", "recovered", "bisecting", "configured", "lost"} {
			runGit(t, clonePath, "branch", name)
		}
		runGit(t, clonePath, "config", "branch.recovered.remote", "origin")
		runGit(t, clonePath, "config", "branch.recovered.merge", "refs/heads/recovered")
		runGit(t, clonePath, "config", "branch.configured.description", "cleanup")
		preview, err := SweepBranches(clonePath)
		if err != nil || !slices.Equal(preview.Gone, []string{"recovered"}) {
			t.Fatalf("preview = %+v, %v", preview, err)
		}
		runGit(t, clonePath, "branch", "new-since-preview")
		runGit(t, clonePath, "branch", "-f", "moved", "HEAD~1")
		runGit(t, clonePath, "update-ref", "refs/remotes/origin/recovered", "HEAD")
		runGit(t, clonePath, "config", "branch.lost.remote", "origin")
		runGit(t, clonePath, "config", "branch.lost.merge", "refs/heads/lost")
		runGit(t, clonePath, "worktree", "add", filepath.Join(t.TempDir(), "linked"), "in-use")
		wt := filepath.Join(t.TempDir(), "bisect")
		runGit(t, clonePath, "worktree", "add", wt, "bisecting")
		runGit(t, wt, "bisect", "start", "HEAD", "HEAD~2")
		deleted, skipped, errs := DeletePreviewedBranches(clonePath, preview)
		if len(errs) > 0 || !slices.Equal(deleted, []string{"configured"}) {
			t.Fatalf("deleted=%v skipped=%v errors=%v", deleted, skipped, errs)
		}
		slices.Sort(skipped)
		if !slices.Equal(skipped, []string{"bisecting", "in-use", "lost", "moved", "recovered"}) {
			t.Fatalf("skipped %v", skipped)
		}
		for _, name := range append(skipped, "new-since-preview") {
			runGit(t, clonePath, "show-ref", "--verify", "refs/heads/"+name)
		}
		if _, err := output(clonePath, "config", "--get", "branch.configured.description"); err == nil {
			t.Fatal("deleted branch retained its local settings")
		}
	})

	t.Run("changed upstream refuses deletion", func(t *testing.T) {
		const name = "upstream-moved"
		const upstream = "refs/remotes/origin/upstream-moved"
		runGit(t, clonePath, "branch", name)
		runGit(t, clonePath, "config", "branch."+name+".remote", "origin")
		runGit(t, clonePath, "config", "branch."+name+".merge", "refs/heads/"+name)
		runGit(t, clonePath, "update-ref", upstream, "HEAD")
		preview, err := SweepBranches(clonePath)
		if err != nil || !slices.Contains(preview.Merged, name) {
			t.Fatalf("preview = %+v, %v", preview, err)
		}
		// Move the upstream after the merge proof but before its transaction.
		pin := preview.Tips[name]
		runGit(t, clonePath, "update-ref", upstream, "HEAD~1")
		ref := "refs/heads/" + name
		if err := deletePinnedBranch(clonePath, preview.DefaultBranch, pin, ref, pin, upstream, pin); err == nil {
			t.Fatal("ref transaction ignored the changed upstream")
		}
		deleted, skipped, errs := DeletePreviewedBranches(clonePath, preview)
		if len(errs) != 0 || slices.Contains(deleted, name) || !slices.Contains(skipped, name) {
			t.Fatalf("deleted=%v skipped=%v errors=%v", deleted, skipped, errs)
		}
		runGit(t, clonePath, "show-ref", "--verify", ref)
	})

}

func TestSweepBranches_SquashMerged(t *testing.T) {
	clonePath, barePath := initTestRepo(t)

	// Create a feature branch with a commit.
	runGit(t, clonePath, "checkout", "-b", "feature-squashed")
	writeFile(t, filepath.Join(clonePath, "squash.txt"), "squashed work\n")
	runGit(t, clonePath, "add", "squash.txt")
	runGit(t, clonePath, "commit", "-m", "feature: squashed work")
	runGit(t, clonePath, "push", "-u", "origin", "feature-squashed")

	// Simulate a squash-merge on the server: create a NEW commit on master
	// with the same changes but a different SHA (as GitHub "Squash and merge" does).
	runGit(t, clonePath, "checkout", "master")
	// Apply the same file change as a new commit (not a merge).
	writeFile(t, filepath.Join(clonePath, "squash.txt"), "squashed work\n")
	runGit(t, clonePath, "add", "squash.txt")
	runGit(t, clonePath, "commit", "-m", "feature: squashed work (#1)")
	runGit(t, clonePath, "push", "origin", "master")

	// Delete the remote branch (as GitHub does after squash-merge).
	runGit(t, barePath, "branch", "-D", "feature-squashed")
	runGit(t, clonePath, "fetch", "--prune")

	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}

	// The branch should be detected as either gone or squashed (or both).
	// Since remote was deleted, it will be "gone". But it also qualifies as squashed.
	// Our de-dup puts gone branches into Gone, skipping them from Squashed.
	found := false
	for _, b := range result.Gone {
		if b == "feature-squashed" {
			found = true
		}
	}
	for _, b := range result.Squashed {
		if b == "feature-squashed" {
			found = true
		}
	}
	if !found {
		t.Errorf("feature-squashed not found in Gone or Squashed.\nGone=%v\nSquashed=%v\nMerged=%v",
			result.Gone, result.Squashed, result.Merged)
	}
}

func TestSweepBranches_SquashMergedLocalOnly(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	// Create a feature branch with a commit (never pushed).
	runGit(t, clonePath, "checkout", "-b", "local-squash")
	writeFile(t, filepath.Join(clonePath, "local-sq.txt"), "local squash\n")
	runGit(t, clonePath, "add", "local-sq.txt")
	runGit(t, clonePath, "commit", "-m", "local squash work")

	// Simulate squash-merge: apply same changes to master as a different commit.
	runGit(t, clonePath, "checkout", "master")
	writeFile(t, filepath.Join(clonePath, "local-sq.txt"), "local squash\n")
	runGit(t, clonePath, "add", "local-sq.txt")
	runGit(t, clonePath, "commit", "-m", "squashed: local squash work")

	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}

	// local-squash was never pushed (no upstream), not git-merged, but its
	// changes are in master via the squash commit → should be in Squashed.
	found := false
	for _, b := range result.Squashed {
		if b == "local-squash" {
			found = true
		}
	}
	if !found {
		t.Errorf("local-squash not found in Squashed. Squashed=%v, Merged=%v, Gone=%v",
			result.Squashed, result.Merged, result.Gone)
	}
	deleted, skipped, errs := DeletePreviewedBranches(clonePath, result)
	if len(deleted) != 0 || len(errs) != 0 || !slices.Equal(skipped, []string{"local-squash"}) {
		t.Fatalf("squash-equivalent branch: deleted=%v skipped=%v errors=%v", deleted, skipped, errs)
	}
	runGit(t, clonePath, "show-ref", "--verify", "refs/heads/local-squash")

	// Advance the base on an unrelated path. The patch remains equivalent
	// even though its tree is now different from the branch tree.
	writeFile(t, filepath.Join(clonePath, "later"), "later work\n")
	runGit(t, clonePath, "add", "later")
	runGit(t, clonePath, "commit", "-m", "advance default")
	// A merge-only branch can have a unique recorded resolution even if
	// cherry prints nothing. It must never qualify for forced deletion.
	runGit(t, clonePath, "checkout", "-b", "merge-only", "master~1")
	runGit(t, clonePath, "merge", "--no-commit", "--no-ff", "master")
	writeFile(t, filepath.Join(clonePath, "resolution"), "unique resolution\n")
	runGit(t, clonePath, "add", "resolution")
	runGit(t, clonePath, "commit", "-m", "merge with unique resolution")
	runGit(t, clonePath, "checkout", "master")
	count := func() string {
		t.Helper()
		n, err := output(clonePath, "count-objects", "-v")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	result, err = SweepBranches(clonePath)
	if err != nil || !slices.Equal(result.Squashed, []string{"local-squash"}) {
		t.Fatalf("advanced base: %+v, %v", result, err)
	}
	if after := count(); after != before {
		t.Errorf("preview wrote objects: before %s after %s", before, after)
	}
	t.Run("promised blobs stay missing", func(t *testing.T) {
		remote := filepath.Join(t.TempDir(), "remote.git")
		runGit(t, clonePath, "clone", "--bare", clonePath, remote)
		runGit(t, remote, "config", "uploadpack.allowFilter", "true")
		partial := filepath.Join(t.TempDir(), "partial")
		url := "file:///" + strings.TrimPrefix(filepath.ToSlash(remote), "/")
		runGit(t, clonePath, "clone", "--filter=blob:none", "--no-checkout", url, partial)
		runGit(t, partial, "branch", "local-squash", "origin/local-squash")
		objects := func() string {
			t.Helper()
			out, err := output(partial, "count-objects", "-v")
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		before := objects()
		p, err := SweepBranches(partial)
		if err != nil || len(p.Squashed) > 0 {
			t.Fatalf("partial preview = %+v, %v", p, err)
		}
		deleted, skipped, errs := DeletePreviewedBranches(partial, result)
		if len(errs) > 0 || len(deleted) > 0 || !slices.Contains(skipped, "local-squash") {
			t.Fatalf("partial confirm: deleted=%v skipped=%v errors=%v", deleted, skipped, errs)
		}
		if after := objects(); before != after {
			t.Fatalf("fetched promised objects: before %s after %s", before, after)
		}
	})
	runGit(t, clonePath, "revert", "--no-edit", "master~1")
	result, err = SweepBranches(clonePath)
	if err != nil || len(result.Squashed) != 0 {
		t.Fatalf("reverted patch: %+v, %v", result, err)
	}

}

func TestSweepBranches_NothingToSweep(t *testing.T) {
	clonePath, _ := initTestRepo(t)

	result, err := SweepBranches(clonePath)
	if err != nil {
		t.Fatalf("SweepBranches: %v", err)
	}
	if len(result.Merged) != 0 {
		t.Errorf("Merged = %v, want []", result.Merged)
	}
	if len(result.Gone) != 0 {
		t.Errorf("Gone = %v, want []", result.Gone)
	}
}

func TestParseStatus(t *testing.T) {
	input := "# branch.oid abc123\x00" +
		"# branch.head main\x00" +
		"# branch.upstream origin/main\x00" +
		"# branch.ab +2 -1\x00" +
		"# future.header some value\x00" +
		"1 .M N... 100644 100644 100644 abc def file.go\x00" +
		"? untracked.txt\x00? another.txt\x00" +
		"u UU N... 100644 100644 100644 100644 abc def ghi conflict.go\x00" +
		"! ignored.txt\x00"
	parsed, err := parseStatusZ(input)
	if err != nil {
		t.Fatal(err)
	}
	want := RepoStatus{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 1, Modified: 1, Changed: 1, Untracked: 2, Conflicts: 1}
	if got := parsed.summary(); got != want {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

// The status header's commit id reaches Head only when it is a full id;
// an unborn branch reports "(initial)".
func TestParseStatusHead(t *testing.T) {
	id := strings.Repeat("a1", 20)
	for _, tc := range []struct{ oid, want string }{
		{id, id},
		{strings.Repeat("b2", 32), strings.Repeat("b2", 32)},
		{"(initial)", ""},
		{"abc123", ""},
	} {
		parsed, err := parseStatusZ("# branch.oid " + tc.oid + "\x00# branch.head (detached)\x00")
		if err != nil {
			t.Fatalf("%q: %v", tc.oid, err)
		}
		if got := parsed.summary().Head; got != tc.want {
			t.Errorf("%q: Head = %q, want %q", tc.oid, got, tc.want)
		}
	}
}

func TestIsUpstreamGoneError(t *testing.T) {
	cases := []struct {
		name string
		msg  string
		want bool
	}{
		{"nil", "", false},
		{"generic auth 401", "authentication failed (HTTP 401) — token is invalid or expired", false},
		{"no route", "dial tcp 192.168.1.1:443: connect: no route to host", false},
		{"network timeout", "context deadline exceeded", false},
		{"GitHub-style remote not found", "remote: Repository not found.\nfatal: repository 'https://github.com/foo/bar.git/' not found", true},
		{"git single-line not found", "fatal: repository 'https://git.example.com/foo/bar.git/' not found", true},
		{"HTTP 404 over https", "fatal: unable to access 'https://example.com/foo.git/': The requested URL returned error: 404", true},
		{"bare HTTP 404 substring", "server said: HTTP 404", true},
		{"bitbucket repo access denied", "fatal: repository access denied.", true},
		{"not a match — generic fatal", "fatal: unable to access 'https://example.com': Could not resolve host", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.msg != "" {
				err = &testErr{tc.msg}
			}
			got := IsUpstreamGoneError(err)
			if got != tc.want {
				t.Fatalf("IsUpstreamGoneError(%q) = %v, want %v", tc.msg, got, tc.want)
			}
		})
	}
}

type testErr struct{ msg string }

func (e *testErr) Error() string { return e.msg }

func TestCloneArgs_TokenStoreHelper(t *testing.T) {
	const cloneURL = "https://alice@example.com/alice/repo.git"
	const helper = "credential.helper=store --file '/config with spaces/credentials/account'"
	opts := CloneOpts{ConfigArgs: []string{"credential.helper=", helper}, Depth: 1, Branch: "main"}
	args := cloneArgs(cloneURL, "/clone destination", opts)
	want := []string{"clone", "--progress", "-c", "credential.helper=", "-c", helper,
		"--depth", "1", "--branch", "main", cloneURL, "/clone destination"}
	if !slices.Equal(args, want) {
		t.Fatalf("clone argv = %q, want %q", args, want)
	}
	for _, arg := range args {
		if strings.Contains(arg, "fake-secret") {
			t.Fatal("token leaked into clone argv")
		}
	}
	for _, tc := range []struct {
		name string
		opts CloneOpts
		flag string
	}{
		{"bare", CloneOpts{Bare: true}, "--bare"},
		{"mirror", CloneOpts{Bare: true, Mirror: true}, "--mirror"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := []string{"clone", "--progress", tc.flag, cloneURL, "/dest"}
			if args := cloneArgs(cloneURL, "/dest", tc.opts); !slices.Equal(args, want) {
				t.Fatalf("clone argv = %q, want %q", args, want)
			}
		})
	}
}

// TestIsIncompleteClone tells a clone git stopped before it finished from
// a finished one, an empty one and a plain repository.
func TestIsIncompleteClone(t *testing.T) {
	clonePath, barePath := initTestRepo(t)
	dir := t.TempDir()

	emptyBare := filepath.Join(dir, "empty.git")
	runGit(t, dir, "init", "--bare", emptyBare)
	emptyClone := filepath.Join(dir, "empty")
	runGit(t, dir, "clone", emptyBare, emptyClone)

	packed := filepath.Join(dir, "packed")
	runGit(t, dir, "clone", barePath, packed)
	runGit(t, packed, "pack-refs", "--all")

	// What a clone killed mid-transfer leaves: git's placeholder head and
	// no refspec yet.
	placeholder := filepath.Join(dir, "placeholder")
	runGit(t, dir, "init", placeholder)
	writeFile(t, filepath.Join(placeholder, ".git", "HEAD"), "ref: refs/heads/.invalid\n")
	runGit(t, placeholder, "config", "remote.origin.url", barePath)

	noRefspec := filepath.Join(dir, "norefspec")
	runGit(t, dir, "init", noRefspec)
	runGit(t, noRefspec, "config", "remote.origin.url", barePath)

	withRemote := filepath.Join(dir, "withremote")
	runGit(t, dir, "init", withRemote)
	runGit(t, withRemote, "remote", "add", "origin", barePath)

	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"finished clone", clonePath, false},
		{"packed refs", packed, false},
		{"empty repository", emptyClone, false},
		{"git init with a remote", withRemote, false},
		{"not a repository", t.TempDir(), false},
		{"placeholder head", placeholder, true},
		{"no commit and no refspec", noRefspec, true},
	} {
		if got := IsIncompleteClone(tc.path); got != tc.want {
			t.Errorf("%s: IsIncompleteClone = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestCheckoutMissing: a clone with a commit and no index is one whose
// files git never wrote (#629); every other repository is not.
func TestCheckoutMissing(t *testing.T) {
	clonePath, barePath := initTestRepo(t)
	dir := t.TempDir()

	noCheckout := filepath.Join(dir, "nocheckout")
	runGit(t, dir, "clone", "--no-checkout", barePath, noCheckout)

	packed := filepath.Join(dir, "packed")
	runGit(t, dir, "clone", "--no-checkout", barePath, packed)
	runGit(t, packed, "pack-refs", "--all")

	detached := filepath.Join(dir, "detached")
	runGit(t, dir, "clone", "--no-checkout", barePath, detached)
	symref, err := os.ReadFile(filepath.Join(detached, ".git", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	ref := strings.TrimPrefix(strings.TrimSpace(string(symref)), "ref: ")
	head, err := os.ReadFile(filepath.Join(detached, ".git", filepath.FromSlash(ref)))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(detached, ".git", "HEAD"), string(head))

	emptyBare := filepath.Join(dir, "empty.git")
	runGit(t, dir, "init", "--bare", emptyBare)
	emptyClone := filepath.Join(dir, "empty")
	runGit(t, dir, "clone", emptyBare, emptyClone)

	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"checked-out clone", clonePath, false},
		{"empty repository", emptyClone, false},
		{"not a repository", t.TempDir(), false},
		{"checkout never ran", noCheckout, true},
		{"checkout never ran, packed refs", packed, true},
		{"checkout never ran, detached", detached, true},
	} {
		if got := CheckoutMissing(tc.path); got != tc.want {
			t.Errorf("%s: CheckoutMissing = %v, want %v", tc.name, got, tc.want)
		}
	}
	if e := checkoutMissingError(noCheckout, "windows"); e.Code != CodeCheckoutFailed || e.Hint != "error.git.checkout_failed" {
		t.Errorf("checkoutMissingError = %+v", e)
	}
}

// TestCheckoutMissingInvalidNames: on Windows a clone whose project holds
// names the system rejects says so; elsewhere it stays a failed checkout.
func TestCheckoutMissingInvalidNames(t *testing.T) {
	clonePath, _ := initTestRepo(t)
	gitIn := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = clonePath
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+clonePath)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	if HasWindowsInvalidNames(clonePath) {
		t.Fatal("a project with valid names reports invalid ones")
	}
	blob := gitIn("x", "hash-object", "-w", "--stdin")
	sub := gitIn("100644 blob "+blob+"\tok.txt\n", "mktree")
	tree := gitIn("040000 tree "+sub+"\tdocs \n100644 blob "+blob+"\treadme.md\n", "mktree")
	commit := gitIn("", "commit-tree", tree, "-m", "names")
	runGit(t, clonePath, "update-ref", "HEAD", commit)
	if !HasWindowsInvalidNames(clonePath) {
		t.Fatal("a folder that ends in a space is not reported")
	}
	if e := checkoutMissingError(clonePath, "windows"); e.Code != CodeInvalidName || e.Hint != "error.git.invalid_name" {
		t.Errorf("windows: checkoutMissingError = %+v", e)
	}
	if e := checkoutMissingError(clonePath, "linux"); e.Code != CodeCheckoutFailed {
		t.Errorf("linux: checkoutMissingError = %+v", e)
	}
}

func TestWindowsInvalidName(t *testing.T) {
	for name, want := range map[string]bool{
		"readme.md": false, "a b": false, ".github": false, "CONSOLE": false, "com0": false, "notes.con": false,
		"a | b.pdf": true, "x:y": true, "q?": true, "star*": true, `back\slash`: true, "tab\tname": true,
		"folder ": true, "folder.": true, "CON": true, "nul.txt": true, "Com1": true, "lpt9.log": true, "aux .md": true,
	} {
		if got := WindowsInvalidName(name); got != want {
			t.Errorf("WindowsInvalidName(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestWorktreeMain: a linked worktree names its main clone, whether git
// wrote the link as an absolute or a relative path; anything else has none.
func TestWorktreeMain(t *testing.T) {
	clonePath, barePath := initTestRepo(t)
	real := func(p string) string {
		t.Helper()
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	tree := filepath.Join(t.TempDir(), "feature")
	runGit(t, clonePath, "worktree", "add", "-q", tree)
	if got := WorktreeMain(tree); got == "" || real(got) != real(clonePath) {
		t.Errorf("WorktreeMain(absolute link) = %q, want %q", got, clonePath)
	}

	// The relative form `git worktree add --relative-paths` writes, built by
	// hand so the test needs no recent git.
	rel := filepath.Join(filepath.Dir(clonePath), "rel")
	if err := os.MkdirAll(rel, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(rel, ".git"), "gitdir: ../clone/.git/worktrees/rel\n")
	admin := filepath.Join(clonePath, ".git", "worktrees", "rel")
	if err := os.MkdirAll(admin, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(admin, "commondir"), "../..\n")
	if got := WorktreeMain(rel); got == "" || real(got) != real(clonePath) {
		t.Errorf("WorktreeMain(relative link) = %q, want %q", got, clonePath)
	}

	for name, p := range map[string]string{"main clone": clonePath, "bare repo": barePath, "plain folder": t.TempDir()} {
		if got := WorktreeMain(p); got != "" {
			t.Errorf("WorktreeMain(%s) = %q, want \"\"", name, got)
		}
	}
}
