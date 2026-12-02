package git

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeSignerEnv turns the test binary into a stand-in for gpg (TestMain):
// "ok" signs, "needs-input" fails when asked not to prompt (as gpg does with
// an uncached passphrase) and signs otherwise, "hang" never answers.
const fakeSignerEnv = "GITBOX_TEST_FAKE_SIGNER"

func runFakeSigner(mode string, args []string) int {
	_, _ = io.Copy(io.Discard, os.Stdin)
	switch {
	case mode == "hang":
		time.Sleep(5 * time.Minute)
		return 0
	case mode == "needs-input" && slices.Contains(args, "--pinentry-mode"):
		os.Stderr.WriteString("gpg: signing failed: Operation cancelled\n")
		return 2
	}
	os.Stderr.WriteString("[GNUPG:] BEGIN_SIGNING H8\n[GNUPG:] SIG_CREATED D 1 8 00 1700000000 FAKE\n")
	os.Stdout.WriteString("-----BEGIN PGP SIGNATURE-----\n\nZmFrZQ==\n-----END PGP SIGNATURE-----\n")
	return 0
}

var saveIdentity = Identity{Name: "Ana García Núñez", Email: "ana@example.invalid"}

// saveRepo is a clone with one commit and isolated Git config.
func saveRepo(t *testing.T) (string, func(...string) string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "global.gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	run := func(args ...string) string {
		t.Helper()
		out, err := output(dir, args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	run("init", "--quiet", "--initial-branch=main")
	run("config", "user.name", "Somebody Else")
	run("config", "user.email", "else@example.invalid")
	writeFile(t, filepath.Join(dir, "a.txt"), "a\n")
	writeFile(t, filepath.Join(dir, "b.txt"), "b\n")
	writeFile(t, filepath.Join(dir, "c.txt"), "c\n")
	run("add", ".")
	run("commit", "--quiet", "-m", "Base")
	return dir, run
}

func commitOf(t *testing.T, dir, head string, paths []string, message string) (CommitResult, error) {
	t.Helper()
	return CommitContext(context.Background(), dir, CommitRequest{Message: message, Paths: paths, ExpectedHead: head, Identity: saveIdentity})
}

func TestCommitCarriesTheIdentityAndTheMessage(t *testing.T) {
	dir, run := saveRepo(t)
	// Inherited variables and repository config both name someone else.
	t.Setenv("GIT_AUTHOR_NAME", "Intruder")
	t.Setenv("GIT_COMMITTER_EMAIL", "intruder@example.invalid")
	writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
	head := run("rev-parse", "HEAD")
	message := "Título con acentos\n\nLínea ñ, 日本語 y — ü\n# esta línea se queda\n"
	res, err := commitOf(t, dir, head, []string{"a.txt"}, message)
	if err != nil || res.Block != "" || res.Hash == "" {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	if got := run("log", "-1", "--format=%an|%ae|%cn|%ce"); got != "Ana García Núñez|ana@example.invalid|Ana García Núñez|ana@example.invalid" {
		t.Errorf("author and committer = %q", got)
	}
	body, err := output(dir, "log", "-1", "--format=%B")
	if err != nil || strings.TrimSuffix(body, "\n") != message {
		t.Errorf("message = %q, want %q (%v)", body, message, err)
	}
	if res.Hash != run("rev-parse", "HEAD") {
		t.Errorf("hash = %s", res.Hash)
	}
	// Positive control: the same environment does reach a plain commit.
	writeFile(t, filepath.Join(dir, "b.txt"), "b2\n")
	run("commit", "--quiet", "-am", "plain")
	if got := run("log", "-1", "--format=%an|%ce"); got != "Intruder|intruder@example.invalid" {
		t.Errorf("control commit = %q, want the inherited identity", got)
	}
}

func TestCommitSavesOnlyTheSelection(t *testing.T) {
	dir, run := saveRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
	writeFile(t, filepath.Join(dir, "b.txt"), "b2\n")
	run("add", "b.txt") // staged, not selected
	run("mv", "c.txt", "d.txt")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	writeFile(t, filepath.Join(dir, "other.txt"), "other\n")

	st, err := ReadCommitState(context.Background(), dir)
	if err != nil || st.Block != "" || st.Branch != "main" {
		t.Fatalf("state = %+v, %v", st, err)
	}
	kinds := map[string]CommitFile{}
	for _, f := range st.Files {
		kinds[f.Path] = f
	}
	if f := kinds["d.txt"]; f.Kind != "renamed" || f.OrigPath != "c.txt" || !f.Staged {
		t.Errorf("rename = %+v", f)
	}
	if f := kinds["new.txt"]; !f.Untracked || f.Kind != "untracked" {
		t.Errorf("untracked = %+v", f)
	}
	if f := kinds["b.txt"]; !f.Staged || f.Kind != "modified" {
		t.Errorf("staged = %+v", f)
	}

	res, err := commitOf(t, dir, st.Head, []string{"a.txt", "d.txt", "new.txt"}, "Save selection")
	if err != nil || res.Block != "" {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	files := strings.Fields(run("show", "--name-status", "--format=", "HEAD"))
	want := []string{"M", "a.txt", "R100", "c.txt", "d.txt", "A", "new.txt"}
	if !slices.Equal(files, want) {
		t.Errorf("committed %v, want %v", files, want)
	}
	if status := run("status", "--porcelain"); status != "M  b.txt\n?? other.txt" {
		t.Errorf("left behind %q, want b.txt still staged and other.txt untracked", status)
	}
}

func TestCommitRefusals(t *testing.T) {
	t.Run("detached HEAD", func(t *testing.T) {
		dir, run := saveRepo(t)
		run("switch", "--quiet", "--detach")
		writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
		res, err := commitOf(t, dir, run("rev-parse", "HEAD"), []string{"a.txt"}, "x")
		if err != nil || res.Block != CommitDetached {
			t.Fatalf("commit = %+v, %v", res, err)
		}
	})
	t.Run("conflict", func(t *testing.T) {
		dir, run := saveRepo(t)
		run("switch", "--quiet", "-c", "other")
		writeFile(t, filepath.Join(dir, "a.txt"), "other\n")
		run("commit", "--quiet", "-am", "other")
		run("switch", "--quiet", "main")
		writeFile(t, filepath.Join(dir, "a.txt"), "main\n")
		run("commit", "--quiet", "-am", "main")
		_, _ = output(dir, "merge", "other")
		res, err := commitOf(t, dir, run("rev-parse", "HEAD"), []string{"a.txt"}, "x")
		if err != nil || res.Block != CommitConflict {
			t.Fatalf("commit = %+v, %v", res, err)
		}
	})
	t.Run("operation in progress", func(t *testing.T) {
		dir, run := saveRepo(t)
		head := run("rev-parse", "HEAD")
		writeFile(t, filepath.Join(dir, ".git", "MERGE_HEAD"), head+"\n")
		writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
		res, err := commitOf(t, dir, head, []string{"a.txt"}, "x")
		if err != nil || res.Block != CommitInProgress {
			t.Fatalf("commit = %+v, %v", res, err)
		}
	})
	t.Run("partially staged", func(t *testing.T) {
		dir, run := saveRepo(t)
		writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
		run("add", "a.txt")
		writeFile(t, filepath.Join(dir, "a.txt"), "a3\n")
		res, err := commitOf(t, dir, run("rev-parse", "HEAD"), []string{"a.txt"}, "x")
		if err != nil || res.Block != CommitPartialStaging {
			t.Fatalf("commit = %+v, %v", res, err)
		}
	})
	t.Run("stale selection, changed HEAD, empty message, nothing selected", func(t *testing.T) {
		dir, run := saveRepo(t)
		head := run("rev-parse", "HEAD")
		writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
		for _, tc := range []struct {
			paths   []string
			head    string
			message string
			want    CommitBlock
		}{
			{[]string{"b.txt"}, head, "x", CommitSelectionChanged},
			{[]string{"a.txt"}, strings.Repeat("0", 40), "x", CommitChangedSincePlan},
			{[]string{"a.txt"}, head, " \n\t", CommitEmptyMessage},
			{nil, head, "x", CommitNothingSelected},
		} {
			res, err := commitOf(t, dir, tc.head, tc.paths, tc.message)
			if err != nil || res.Block != tc.want {
				t.Errorf("%v = %+v, %v; want %s", tc, res, err, tc.want)
			}
		}
		if run("rev-parse", "HEAD") != head {
			t.Error("a refused commit moved HEAD")
		}
	})
}

func TestCommitOnABranchWithoutCommits(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	isolateGit(t)
	if err := run(dir, "init", "--quiet", "--initial-branch=main"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "first.txt"), "first\n")
	st, err := ReadCommitState(context.Background(), dir)
	if err != nil || st.Head != "" || st.Block != "" {
		t.Fatalf("state = %+v, %v", st, err)
	}
	res, err := commitOf(t, dir, "", []string{"first.txt"}, "First version")
	if err != nil || res.Hash == "" {
		t.Fatalf("commit = %+v, %v", res, err)
	}
}

const hookCanary = "gbx-canary-hook-0f3a9c"

func TestFailingPreCommitHookLeavesNoCommit(t *testing.T) {
	dir, run := saveRepo(t)
	hook := filepath.Join(dir, ".git", "hooks", "pre-commit")
	writeFile(t, hook, "#!/bin/sh\necho \"token "+hookCanary+"\" >&2\nexit 1\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	head := run("rev-parse", "HEAD")
	writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	statusBefore := run("status", "--porcelain")

	_, err := commitOf(t, dir, head, []string{"a.txt", "new.txt"}, "Rejected")
	ge, ok := errors.AsType[*GitError](err)
	if !ok || ge.Code != CodeHookRejected || ge.Hint != "error.git.hook_rejected" {
		t.Fatalf("err = %#v, want hook_rejected", err)
	}
	if strings.Contains(err.Error(), hookCanary) || strings.Contains(err.Error(), "token") {
		t.Errorf("the hook's output leaked: %q", err.Error())
	}
	if !strings.Contains(ge.stderr, hookCanary) {
		t.Error("positive control: the hook did not run")
	}
	if run("rev-parse", "HEAD") != head {
		t.Error("a rejected commit moved HEAD")
	}
	if status := run("status", "--porcelain"); status != statusBefore {
		t.Errorf("status = %q, want %q: the new file must leave the index again", status, statusBefore)
	}
}

func TestCommitSigning(t *testing.T) {
	setup := func(t *testing.T, mode string) (string, func(...string) string) {
		dir, run := saveRepo(t)
		run("config", "commit.gpgSign", "true")
		run("config", "gpg.program", os.Args[0])
		t.Setenv(fakeSignerEnv, mode)
		writeFile(t, filepath.Join(dir, "a.txt"), "a2\n")
		return dir, run
	}
	t.Run("signing that needs no input signs", func(t *testing.T) {
		dir, run := setup(t, "ok")
		if state, err := ProbeCommitSigning(context.Background(), dir, saveIdentity); err != nil || state != SigningReady {
			t.Fatalf("probe = %q, %v", state, err)
		}
		res, err := commitOf(t, dir, run("rev-parse", "HEAD"), []string{"a.txt"}, "Signed")
		if err != nil || res.Hash == "" {
			t.Fatalf("commit = %+v, %v", res, err)
		}
		if raw := run("cat-file", "commit", "HEAD"); !strings.Contains(raw, "gpgsig -----BEGIN PGP SIGNATURE-----") {
			t.Errorf("the commit is not signed:\n%s", raw)
		}
	})
	t.Run("signing that needs input is refused at once", func(t *testing.T) {
		dir, run := setup(t, "needs-input")
		head := run("rev-parse", "HEAD")
		started := time.Now()
		res, err := commitOf(t, dir, head, []string{"a.txt"}, "Needs a passphrase")
		if err != nil || res.Block != CommitSigning {
			t.Fatalf("commit = %+v, %v", res, err)
		}
		if spent := time.Since(started); spent > 5*time.Second {
			t.Errorf("the refusal took %v", spent)
		}
		if run("rev-parse", "HEAD") != head {
			t.Error("HEAD moved")
		}
	})
	t.Run("a signer that waits is refused at the deadline", func(t *testing.T) {
		dir, run := setup(t, "hang")
		previous := probeTimeout
		probeTimeout = 300 * time.Millisecond
		t.Cleanup(func() { probeTimeout = previous })
		started := time.Now()
		res, err := commitOf(t, dir, run("rev-parse", "HEAD"), []string{"a.txt"}, "Waits for a touch")
		if err != nil || res.Block != CommitSigning {
			t.Fatalf("commit = %+v, %v", res, err)
		}
		if spent := time.Since(started); spent > 8*time.Second {
			t.Errorf("the refusal took %v", spent)
		}
	})
	t.Run("another ssh signer cannot be probed", func(t *testing.T) {
		dir, _ := setup(t, "ok")
		if err := run(dir, "config", "gpg.format", "ssh"); err != nil {
			t.Fatal(err)
		}
		if err := run(dir, "config", "gpg.ssh.program", os.Args[0]); err != nil {
			t.Fatal(err)
		}
		if err := run(dir, "config", "user.signingKey", "key::ssh-ed25519 AAAA"); err != nil {
			t.Fatal(err)
		}
		if state, err := ProbeCommitSigning(context.Background(), dir, saveIdentity); err != nil || state != SigningNeedsInput {
			t.Fatalf("probe = %q, %v", state, err)
		}
	})
	t.Run("off", func(t *testing.T) {
		dir, _ := saveRepo(t)
		if state, err := ProbeCommitSigning(context.Background(), dir, saveIdentity); err != nil || state != SigningOff {
			t.Fatalf("probe = %q, %v", state, err)
		}
	})
}
