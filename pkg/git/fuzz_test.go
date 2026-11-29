package git

import (
	"bufio"
	"slices"
	"strings"
	"testing"
)

func FuzzStatusRecords(f *testing.F) {
	f.Add("a.txt")
	f.Add(" -file\n\".txt ")
	f.Add("file\x00other")
	f.Add("2 R. N... 100644 100644 100644 a b R100 new\x00old\x00")
	f.Fuzz(func(t *testing.T, input string) {
		if parsed, err := parseStatusZ(input); err == nil {
			_ = parsed.summary()
			_, _ = parsed.details()
		}

		path := "file-" + strings.ReplaceAll(input, "\x00", "")
		oldPath := "old-" + path
		records := "2 R. N... 100644 100644 100644 a b R100 " + path + "\x00" + oldPath + "\x00" +
			"1 .M N... 100644 100644 100644 a b " + path + "\x00" +
			"u UU N... 100644 100644 100644 100644 a b c " + path + "\x00" +
			"? " + path + "\x00"
		parsed, err := parseStatusZ(records)
		if err != nil {
			t.Fatal(err)
		}
		if want := (RepoStatus{Added: 1, Modified: 1, Changed: 2, Conflicts: 1, Untracked: 1}); parsed.summary() != want {
			t.Errorf("summary = %+v, want %+v", parsed.summary(), want)
		}
		changed, untracked := parsed.details()
		want := []FileChange{{Kind: "renamed", Path: oldPath + " → " + path}, {Kind: "modified", Path: path}, {Kind: "conflict", Path: path}}
		if !slices.Equal(changed, want) || !slices.Equal(untracked, []string{path}) {
			t.Errorf("details did not preserve the generated paths and change kinds")
		}
	})
}

// FuzzPackedRefLookup holds the packed-refs reader to a plain reading of
// the format: a header only on the first line, peeled lines after a ref,
// and "<id> <ref>" lines. It must accept exactly the files that reading
// accepts and find exactly the refs it lists.
func FuzzPackedRefLookup(f *testing.F) {
	id := strings.Repeat("0123456789", 4)
	f.Add("# pack-refs with: peeled fully-peeled sorted \n" + id + " refs/heads/main\n^" + id + "\n")
	f.Add(id + " refs/heads/master\r\n" + id + " refs/heads/main")
	f.Add(id + " refs/heads/mainline\n")
	f.Add("^" + id + "\n# late\n")
	f.Add(id + "  refs/heads/main\n\n")
	f.Fuzz(func(t *testing.T, content string) {
		want := map[string]bool{"refs/heads/main": true, "refs/heads/master": true}
		listed := map[string]bool{}
		ok := scanPackedRefs(bufio.NewScanner(strings.NewReader(content)), want, listed)

		lines := strings.Split(content, "\n")
		if lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		plain, plainOK := map[string]bool{}, true
		for i, line := range lines {
			line = strings.TrimSuffix(line, "\r")
			if len(line) >= 64<<10 {
				plainOK = false
				break
			}
			if i == 0 && strings.HasPrefix(line, "# ") {
				continue
			}
			if rest, peeled := strings.CutPrefix(line, "^"); peeled {
				if !isObjectID(rest) {
					plainOK = false
				}
				continue
			}
			oid, ref, cut := strings.Cut(line, " ")
			if !cut || !isObjectID(oid) || ref == "" {
				plainOK = false
				continue
			}
			if want[ref] {
				plain[ref] = true
			}
		}
		if ok != plainOK {
			t.Fatalf("accepted = %v, plain reading = %v", ok, plainOK)
		}
		if ok && (listed["refs/heads/main"] != plain["refs/heads/main"] || listed["refs/heads/master"] != plain["refs/heads/master"]) {
			t.Fatalf("listed %v, plain reading %v", listed, plain)
		}
	})
}

func FuzzParseOriginHeads(f *testing.F) {
	sha := strings.Repeat("0123456789", 4)
	f.Add("ref: refs/heads/main\tHEAD\n" + sha + "\tHEAD\n" + sha + "\trefs/heads/x\n")
	f.Add(sha + "\trefs/other/refs/heads/x\n")
	f.Add("ref: refs/heads/\tHEAD\n")
	f.Add("\t\n\t")
	want := map[string]bool{"HEAD": true, "refs/heads/x": true, "refs/heads/main": true}
	f.Fuzz(func(t *testing.T, out string) {
		heads, err := parseOriginHeads(out, want)
		if err != nil {
			return
		}
		if heads.Head != "" && !isObjectID(heads.Head) {
			t.Fatalf("head %q is not an object ID", heads.Head)
		}
		for branch, commit := range heads.Heads {
			if !isObjectID(commit) {
				t.Fatalf("head of %q is %q", branch, commit)
			}
			if !want["refs/heads/"+branch] && branch != heads.DefaultBranch {
				t.Fatalf("unrequested branch %q", branch)
			}
		}
	})
}

func FuzzParseTracking(f *testing.F) {
	sha := strings.Repeat("ab", 20)
	f.Add("*\x00refs/heads/main\x00" + sha + "\x00\x00origin\x00refs/heads/main\n" +
		" \x00refs/remotes/origin/main\x00" + sha + "\x00\x00\x00\n" +
		" \x00refs/remotes/origin/HEAD\x00" + sha + "\x00refs/remotes/origin/main\x00\x00\n")
	f.Add("*\x00refs/heads/a\x00" + sha + "\x00\x00\x00\n*\x00refs/heads/b\x00" + sha + "\x00\x00\x00\n")
	f.Add("x\x00\x00\x00")
	f.Fuzz(func(t *testing.T, out string) {
		tracking, current, err := parseTracking(out)
		if err != nil {
			return
		}
		if current != (tracking.Branch != "") {
			t.Fatalf("current = %v with branch %q", current, tracking.Branch)
		}
		for branch, commit := range tracking.Origin {
			if branch == "" || branch == "HEAD" || !isObjectID(commit) {
				t.Fatalf("origin entry %q = %q", branch, commit)
			}
		}
	})
}
