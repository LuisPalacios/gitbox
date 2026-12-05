package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// detailFixture extends the graph fixture (#574) with a tag on a merge, a
// version authored with another email that renames a file and adds a
// binary one, and a message with a body.
func detailFixture(t *testing.T) string {
	t.Helper()
	clone := graphFixture(t)
	runGit(t, clone, "tag", "v1", ":/merge feature")
	runGit(t, clone, "mv", "README.md", "README.txt")
	if err := os.WriteFile(filepath.Join(clone, "logo.bin"), []byte{0, 1, 2, 0, 255, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, clone, "add", "logo.bin")
	runGit(t, clone, "commit", "--author", "Test <test@elsewhere.org>", "-m", "rename and logo", "-m", "Second paragraph.\n\nThird one.")
	return clone
}

func rev(t *testing.T, clone, name string) string {
	t.Helper()
	return strings.TrimSpace(mustOutput(t, clone, "rev-parse", name))
}

func readDetail(t *testing.T, clone, hash string) CommitDetail {
	t.Helper()
	d, err := ReadCommitDetail(context.Background(), clone, hash)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func refNames(d CommitDetail) []string {
	names := []string{}
	for _, r := range d.Refs {
		names = append(names, r.Name)
	}
	return names
}

func TestReadCommitDetail(t *testing.T) {
	clone := detailFixture(t)

	t.Run("HEAD, renamed and binary, another email, with a body", func(t *testing.T) {
		d := readDetail(t, clone, rev(t, clone, "HEAD"))
		if d.Subject != "rename and logo" || d.Body != "Second paragraph.\n\nThird one." {
			t.Errorf("message %q / %q", d.Subject, d.Body)
		}
		if d.Author.Email != "test@elsewhere.org" || d.Committer.Email != "test@test.com" || d.Author.Time == 0 {
			t.Errorf("people %+v / %+v", d.Author, d.Committer)
		}
		if !d.OnHead || d.Distance != 0 || !d.Local || d.Remote || d.Signed {
			t.Errorf("place onHead=%v distance=%d local=%v remote=%v signed=%v", d.OnHead, d.Distance, d.Local, d.Remote, d.Signed)
		}
		if !slices.Equal(refNames(d), []string{"master"}) {
			t.Errorf("refs %v", refNames(d))
		}
		if len(d.Parents) != 1 || d.Parents[0].Subject != "local work" || d.Parents[0].Branch != "" {
			t.Errorf("parents %+v", d.Parents)
		}
		want := []VersionFile{
			{Path: "README.txt", OldPath: "README.md", Kind: "R"},
			{Path: "logo.bin", Kind: "A", Binary: true},
		}
		if !slices.Equal(d.Files, want) || d.FilesTotal != 2 || d.FilesUnavailable {
			t.Errorf("files %+v total=%d unavailable=%v", d.Files, d.FilesTotal, d.FilesUnavailable)
		}
	})

	t.Run("unpublished parent counts its distance", func(t *testing.T) {
		d := readDetail(t, clone, rev(t, clone, "HEAD~1"))
		if d.Subject != "local work" || !d.OnHead || d.Distance != 1 || d.Remote {
			t.Errorf("detail %+v", d)
		}
		if len(d.Files) != 1 || d.Files[0] != (VersionFile{Path: "log.txt", Kind: "M", Added: 1, Removed: 1}) || d.Added != 1 || d.Removed != 1 {
			t.Errorf("files %+v +%d -%d", d.Files, d.Added, d.Removed)
		}
	})

	t.Run("only on a remote-tracking branch", func(t *testing.T) {
		d := readDetail(t, clone, rev(t, clone, "origin/master"))
		if d.Subject != "remote work" || d.OnHead || d.Distance != -1 || d.Local || !d.Remote {
			t.Errorf("detail %+v", d)
		}
		if !slices.Equal(refNames(d), []string{"origin/master"}) || !d.Refs[0].Remote {
			t.Errorf("refs %+v", d.Refs)
		}
	})

	t.Run("merge with a tag", func(t *testing.T) {
		d := readDetail(t, clone, rev(t, clone, "v1"))
		if d.Subject != "merge feature" || len(d.Parents) != 2 {
			t.Fatalf("detail %+v", d)
		}
		if d.Parents[0].Subject != "master work" || d.Parents[1].Subject != "feature work" || d.Parents[1].Branch != "feature" {
			t.Errorf("parents %+v", d.Parents)
		}
		if !slices.ContainsFunc(d.Refs, func(r CommitRef) bool { return r.Name == "v1" && r.Tag }) ||
			!slices.ContainsFunc(d.Refs, func(r CommitRef) bool { return r.Name == "origin/master" && r.Remote }) {
			t.Errorf("refs %+v", d.Refs)
		}
		// Against the first parent, the merge brings in the feature's line.
		if len(d.Files) != 1 || d.Files[0].Path != "log.txt" {
			t.Errorf("files %+v", d.Files)
		}
	})

	t.Run("a merge parent whose branch is gone", func(t *testing.T) {
		runGit(t, clone, "branch", "-D", "oct-c")
		d := readDetail(t, clone, rev(t, clone, ":/octopus merge"))
		if len(d.Parents) != 3 || d.Parents[1].Branch != "oct-b" || d.Parents[2].Branch != "" || d.Parents[2].Subject != "octopus c" {
			t.Errorf("parents %+v", d.Parents)
		}
	})

	t.Run("root version", func(t *testing.T) {
		d := readDetail(t, clone, rev(t, clone, ":/^initial"))
		if len(d.Parents) != 0 || len(d.Files) != 1 || d.Files[0] != (VersionFile{Path: "README.md", Kind: "A", Added: 1}) {
			t.Errorf("detail %+v", d)
		}
		if d.Distance <= 1 || !d.OnHead {
			t.Errorf("distance %d", d.Distance)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		for _, h := range []string{"", "HEAD", "master", strings.Repeat("A", 40), strings.Repeat("0", 39), "--all"} {
			if _, err := ReadCommitDetail(context.Background(), clone, h); err == nil {
				t.Errorf("%q was accepted", h)
			}
		}
		if _, err := ReadCommitDetail(context.Background(), clone, strings.Repeat("0", 40)); err == nil {
			t.Error("a missing version was read")
		}
	})
}

func TestReadCommitDetailFileCap(t *testing.T) {
	clone, _ := initTestRepo(t)
	for i := range maxCommitFiles + 3 {
		writeFile(t, filepath.Join(clone, fmt.Sprintf("f%03d", i)), "a\nb\n")
	}
	runGit(t, clone, "add", ".")
	runGit(t, clone, "commit", "-m", "many")
	d := readDetail(t, clone, rev(t, clone, "HEAD"))
	if len(d.Files) != maxCommitFiles || d.FilesTotal != maxCommitFiles+3 || d.Added != 2*(maxCommitFiles+3) {
		t.Errorf("listed %d of %d, +%d", len(d.Files), d.FilesTotal, d.Added)
	}
}

func TestParseCommitFilesRefusesMismatch(t *testing.T) {
	if _, err := parseCommitFiles("M\x00a\x00M\x00b\x00", "1\t1\ta\x00"); err == nil {
		t.Error("fewer numstat records than files were accepted")
	}
	if _, err := parseCommitFiles("R100\x00a\x00", ""); err == nil {
		t.Error("a short rename record was accepted")
	}
}

func TestReadCommitDetailPartialCloneStaysLocal(t *testing.T) {
	source := detailFixture(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, source, "clone", "--bare", source, remote)
	runGit(t, remote, "config", "uploadpack.allowFilter", "true")
	partial := filepath.Join(t.TempDir(), "partial")
	url := "file:///" + strings.TrimPrefix(filepath.ToSlash(remote), "/")
	runGit(t, source, "clone", "--filter=blob:none", url, partial)
	if err := os.Rename(remote, remote+".gone"); err != nil {
		t.Fatal(err)
	}
	before := snapshotClone(t, partial)
	// The parent's log.txt was never fetched: its line counts need it.
	d := readDetail(t, partial, rev(t, partial, "HEAD~1"))
	if d.Subject != "local work" || !d.FilesUnavailable || len(d.Files) != 0 || d.FilesTotal != 0 || !d.OnHead {
		t.Errorf("detail %+v", d)
	}
	if after := snapshotClone(t, partial); after != before {
		t.Fatal("reading the detail changed the clone")
	}
}
