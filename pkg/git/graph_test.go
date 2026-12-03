package git

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// graphFixture builds a clone with a feature merge, an octopus merge, a
// second root merged in, an unpublished commit, an incoming commit and a
// detached HEAD (#548).
func graphFixture(t *testing.T) string {
	t.Helper()
	clone, bare := initTestRepo(t)
	commit := func(msg string) {
		t.Helper()
		writeFile(t, filepath.Join(clone, "log.txt"), msg+"\n")
		runGit(t, clone, "add", "log.txt")
		runGit(t, clone, "commit", "-m", msg)
	}
	commit("second")
	runGit(t, clone, "checkout", "-b", "feature")
	commit("feature work")
	runGit(t, clone, "checkout", "master")
	commit("master work")
	runGit(t, clone, "merge", "--no-ff", "-X", "theirs", "-m", "merge feature", "feature")
	for _, b := range []string{"a", "b", "c"} {
		runGit(t, clone, "checkout", "-b", "oct-"+b, "master")
		writeFile(t, filepath.Join(clone, b+".txt"), b+"\n")
		runGit(t, clone, "add", b+".txt")
		runGit(t, clone, "commit", "-m", "octopus "+b)
	}
	runGit(t, clone, "checkout", "master")
	runGit(t, clone, "merge", "-m", "octopus merge", "oct-a", "oct-b", "oct-c")
	runGit(t, clone, "checkout", "--orphan", "other")
	runGit(t, clone, "rm", "-rf", "--quiet", ".")
	writeFile(t, filepath.Join(clone, "other.txt"), "other\n")
	runGit(t, clone, "add", "other.txt")
	runGit(t, clone, "commit", "-m", "second root")
	runGit(t, clone, "checkout", "master")
	runGit(t, clone, "merge", "--allow-unrelated-histories", "-m", "merge other root", "other")
	runGit(t, clone, "push", "origin", "master")
	// One commit only the server has, fetched: incoming.
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, filepath.Dir(other), "clone", bare, other)
	runGit(t, other, "config", "user.name", "Other")
	runGit(t, other, "config", "user.email", "other@test.com")
	writeFile(t, filepath.Join(other, "remote.txt"), "remote\n")
	runGit(t, other, "add", "remote.txt")
	runGit(t, other, "commit", "-m", "remote work")
	runGit(t, other, "push", "origin", "master")
	runGit(t, clone, "fetch", "origin")
	// One commit only the clone has: unpublished.
	commit("local work")
	return clone
}

func gitLines(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	out, err := output(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(out)
}

// readAllGraph reads every page, as Load older history does.
func readAllGraph(t *testing.T, clone string, unsaved bool) []GraphRow {
	t.Helper()
	var rows []GraphRow
	skip := 0
	for {
		page, err := ReadGraph(context.Background(), clone, skip, unsaved)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, page.Rows...)
		for _, r := range page.Rows {
			if !r.Unsaved {
				skip++
			}
		}
		if !page.More {
			return rows
		}
	}
}

func TestReadGraphFixture(t *testing.T) {
	clone := graphFixture(t)
	rows := readAllGraph(t, clone, false)

	want := gitLines(t, clone, "rev-list", "--branches", "--remotes", "HEAD")
	got := []string{}
	byHash := map[string]GraphRow{}
	for _, r := range rows {
		got = append(got, r.Hash)
		byHash[r.Hash] = r
	}
	slices.Sort(want)
	sorted := slices.Clone(got)
	slices.Sort(sorted)
	if !slices.Equal(sorted, want) {
		t.Fatalf("graph commits differ from rev-list: got %d, want %d", len(got), len(want))
	}
	commits := make([]LayoutCommit, len(rows))
	layout := make([]LayoutRow, len(rows))
	for i, r := range rows {
		commits[i], layout[i] = LayoutCommit{Hash: r.Hash, Parents: r.Parents}, r.Layout()
		if parents := gitLines(t, clone, "rev-list", "--parents", "-n1", r.Hash)[1:]; !slices.Equal(parents, r.Parents) {
			t.Errorf("%s parents %v, want %v", r.Subject, r.Parents, parents)
		}
	}
	if err := checkLayout(commits, layout, true); err != nil {
		t.Fatal(err)
	}
	roots := 0
	for _, r := range rows {
		if len(r.Parents) == 0 {
			roots++
		}
		if r.Subject == "octopus merge" && len(r.Out) != 3 {
			t.Errorf("octopus merge has %d lines out", len(r.Out))
		}
	}
	if roots != 2 {
		t.Errorf("%d roots, want 2", roots)
	}

	head := strings.TrimSpace(mustOutput(t, clone, "rev-parse", "HEAD"))
	if !byHash[head].Head || !slices.ContainsFunc(byHash[head].Refs, func(r GraphRef) bool { return r.Name == "master" && r.Current }) {
		t.Errorf("HEAD row %+v", byHash[head])
	}
	if !byHash[head].Unpublished {
		t.Errorf("the local commit is not marked unpublished")
	}
	upstream := strings.TrimSpace(mustOutput(t, clone, "rev-parse", "origin/master"))
	if r := byHash[upstream]; !r.Incoming || !slices.ContainsFunc(r.Refs, func(r GraphRef) bool { return r.Name == "origin/master" && r.Remote && r.Upstream }) {
		t.Errorf("upstream row %+v", r)
	}
	for _, name := range []string{"feature", "oct-a", "oct-b", "oct-c", "other"} {
		tip := strings.TrimSpace(mustOutput(t, clone, "rev-parse", name))
		if !slices.ContainsFunc(byHash[tip].Refs, func(r GraphRef) bool { return r.Name == name && !r.Remote }) {
			t.Errorf("branch %s has no label on its tip", name)
		}
	}
	if !byHash[head].Main {
		t.Errorf("master's tip is not on the main line")
	}
	// Only the default branch and its copy on origin carry the default mark.
	for _, r := range rows {
		for _, ref := range r.Refs {
			if want := ref.Name == "master" || ref.Name == "origin/master"; ref.Default != want {
				t.Errorf("ref %s default=%v, want %v", ref.Name, ref.Default, want)
			}
		}
	}

	t.Run("unsaved changes sit above HEAD", func(t *testing.T) {
		page, err := ReadGraph(context.Background(), clone, 0, true)
		if err != nil {
			t.Fatal(err)
		}
		first := page.Rows[0]
		if !first.Unsaved || first.Hash != "" || len(first.Out) != 1 || !first.Out[0].Dashed || first.Parents[0] != head {
			t.Fatalf("first row %+v", first)
		}
	})

	t.Run("detached HEAD", func(t *testing.T) {
		runGit(t, clone, "checkout", "--detach", "feature")
		page, err := ReadGraph(context.Background(), clone, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		if !page.Detached || page.Branch != "" || page.Upstream != "" {
			t.Fatalf("page %+v", page)
		}
		tip := strings.TrimSpace(mustOutput(t, clone, "rev-parse", "feature"))
		for _, r := range page.Rows {
			if r.Head != (r.Hash == tip) || r.Unpublished || r.Incoming {
				t.Errorf("row %s head=%v unpublished=%v incoming=%v", r.Subject, r.Head, r.Unpublished, r.Incoming)
			}
		}
		runGit(t, clone, "checkout", "master")
	})
}

func mustOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := output(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReadGraphPages(t *testing.T) {
	clone, _ := initTestRepo(t)
	// More than one page of history, made without a commit per process.
	script := strings.Builder{}
	for i := range GraphPageSize + 30 {
		from := ""
		if i == 0 {
			from = "from master^0\n" // later commits continue the stream's branch
		}
		fmt.Fprintf(&script, "commit refs/heads/master\ncommitter T <t@t> %d +0000\ndata <<E\nc%d\nE\n%s\n", 1700000000+i, i, from)
	}
	cmd := strings.NewReader(script.String())
	if _, err := Default.Run(context.Background(), Request{Dir: clone, Args: []string{"fast-import", "--quiet"}, Stdin: cmd}); err != nil {
		t.Fatal(err)
	}
	first, err := ReadGraph(context.Background(), clone, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Rows) != GraphPageSize || !first.More {
		t.Fatalf("first page: %d rows, more=%v", len(first.Rows), first.More)
	}
	second, err := ReadGraph(context.Background(), clone, GraphPageSize, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Rows) != 31 || second.More || second.Rows[0].Hash == first.Rows[GraphPageSize-1].Hash {
		t.Fatalf("second page: %d rows, more=%v", len(second.Rows), second.More)
	}
	if _, err := ReadGraph(context.Background(), clone, -1, false); err == nil {
		t.Error("a negative position was accepted")
	}
}

func TestReadGraphEmptyClone(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "empty")
	page, err := ReadGraph(context.Background(), filepath.Join(dir, "empty"), 0, true)
	if err != nil || len(page.Rows) != 0 || page.More {
		t.Fatalf("empty clone: %+v, %v", page, err)
	}
}

// snapshotClone hashes the files of a clone's .git folder that a read must
// not change (index, refs, HEAD, config, objects) and its working files.
func snapshotClone(t *testing.T, dir string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		fmt.Fprintf(h, "%s %x\n", filepath.ToSlash(rel), sha256.Sum256(body))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestReadGraphPartialCloneStaysLocal(t *testing.T) {
	source := graphFixture(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, source, "clone", "--bare", source, remote)
	runGit(t, remote, "config", "uploadpack.allowFilter", "true")
	partial := filepath.Join(t.TempDir(), "partial")
	url := "file:///" + strings.TrimPrefix(filepath.ToSlash(remote), "/")
	runGit(t, source, "clone", "--filter=blob:none", url, partial)
	runGit(t, partial, "config", "user.name", "Test")
	runGit(t, partial, "config", "user.email", "test@test.com")
	writeFile(t, filepath.Join(partial, "dirty.txt"), "unsaved\n")
	// The promisor remote disappears: any fetch would fail the read.
	if err := os.Rename(remote, remote+".gone"); err != nil {
		t.Fatal(err)
	}
	before := snapshotClone(t, partial)
	rows := readAllGraph(t, partial, true)
	if len(rows) < 10 {
		t.Fatalf("partial clone graph has %d rows", len(rows))
	}
	if after := snapshotClone(t, partial); after != before {
		t.Fatal("reading the graph changed the clone")
	}
}
