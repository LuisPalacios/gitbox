package git

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The file reader below answers DefaultBranchContext from the files-backend
// refs on disk, so the status sweep starts no git process for it. It only
// answers what it can prove gives the same result as git's own lookup;
// anything else (reftable, an unreadable or unusual ref, a linked worktree
// whose common directory cannot be read) makes it give up, and the caller
// asks git as before.

// maxLooseRef bounds the size of a loose ref file the reader accepts.
const maxLooseRef = 4096

// looseKind is what a loose ref file holds.
type looseKind int

const (
	looseAbsent   looseKind = iota // no file: the ref may be packed
	looseObject                    // an object ID
	looseSymbolic                  // "ref: <target>"
)

// defaultBranchFromFiles resolves the default branch the way
// defaultBranchGit does: origin/HEAD when it is a symbolic ref into
// refs/remotes/origin/, else the first of main and master that exists.
// found reports whether it named a branch. ok is false when the files do
// not settle the answer and git must be asked.
func defaultBranchFromFiles(repoPath string) (name string, found, ok bool) {
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_COMMON_DIR") != "" || os.Getenv("GIT_OBJECT_DIRECTORY") != "" {
		return "", false, false
	}
	dir, err := gitDir(repoPath)
	if err != nil {
		return "", false, false
	}
	common, err := commonDir(dir)
	if err != nil {
		return "", false, false
	}
	if _, err := os.Lstat(filepath.Join(common, "reftable")); !errors.Is(err, fs.ErrNotExist) {
		return "", false, false // reftable, or a folder that cannot be read
	}
	for _, part := range [...]string{"refs", "objects"} {
		// Git's own test for a git directory; a worktree's admin folder
		// without its commondir link fails it.
		if info, err := os.Stat(filepath.Join(common, part)); err != nil || !info.IsDir() {
			return "", false, false
		}
	}

	kind, value, ok := readLooseRef(common, "refs/remotes/origin/HEAD")
	if !ok {
		return "", false, false
	}
	if kind == looseSymbolic {
		if !validRefName(value) {
			return "", false, false
		}
		if branch, cut := strings.CutPrefix(value, "refs/remotes/origin/"); cut && branch != "" {
			return branch, true, true
		}
	}
	// A symbolic ref names any other target, an object ID, or nothing:
	// symbolic-ref gives no origin branch and git probes main and master.
	// Symbolic refs are never packed, so packed-refs cannot change that.

	var packed map[string]bool
	for _, candidate := range [...]string{"main", "master"} {
		ref := "refs/heads/" + candidate
		kind, _, ok := readLooseRef(common, ref)
		if !ok || kind == looseSymbolic {
			return "", false, false // rev-parse would follow it
		}
		if kind == looseObject {
			return candidate, true, true
		}
		if packed == nil {
			if packed, ok = readPackedRefs(common, "refs/heads/main", "refs/heads/master"); !ok {
				return "", false, false
			}
		}
		if packed[ref] {
			return candidate, true, true
		}
	}
	return "", false, true
}

// readLooseRef reads the loose ref at <common>/<ref>. A missing file, or a
// folder there (refs below that name), is looseAbsent. ok is false for a
// file the reader cannot vouch for: unreadable, a symbolic link, too large,
// or content that is neither an object ID nor a symbolic ref.
func readLooseRef(common, ref string) (kind looseKind, value string, ok bool) {
	path := filepath.Join(common, filepath.FromSlash(ref))
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return looseAbsent, "", true
	case err != nil:
		return 0, "", false
	case info.IsDir():
		return looseAbsent, "", true
	case !info.Mode().IsRegular() || info.Size() > maxLooseRef:
		return 0, "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, "", false
	}
	content := strings.TrimRight(string(data), " \t\r\n")
	if target, symbolic := strings.CutPrefix(content, "ref:"); symbolic {
		target = strings.TrimLeft(target, " \t")
		if target == "" {
			return 0, "", false
		}
		return looseSymbolic, target, true
	}
	if !isObjectID(content) || strings.Trim(content, "0") == "" {
		return 0, "", false // garbage, or the null ID git treats as broken
	}
	return looseObject, content, true
}

// readPackedRefs reports which of refs <common>/packed-refs lists. A
// missing file lists none. ok is false when the file cannot be read or
// holds a line that is not a header, a peeled line or "<id> <ref>".
func readPackedRefs(common string, refs ...string) (map[string]bool, bool) {
	listed := make(map[string]bool, len(refs))
	f, err := os.Open(filepath.Join(common, "packed-refs"))
	if errors.Is(err, fs.ErrNotExist) {
		return listed, true
	}
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	want := make(map[string]bool, len(refs))
	for _, r := range refs {
		want[r] = true
	}
	if !scanPackedRefs(bufio.NewScanner(f), want, listed) {
		return nil, false
	}
	return listed, true
}

// scanPackedRefs marks in listed each wanted ref the packed-refs lines of
// sc name. It reports false for a line it does not recognize or a read
// error.
func scanPackedRefs(sc *bufio.Scanner, want, listed map[string]bool) bool {
	sc.Buffer(make([]byte, 0, 4096), 64<<10)
	first := true
	for sc.Scan() {
		line := sc.Text()
		header := first && strings.HasPrefix(line, "# ")
		first = false
		switch {
		case header:
			continue
		case strings.HasPrefix(line, "^"):
			if !isObjectID(line[1:]) {
				return false
			}
			continue
		}
		id, ref, cut := strings.Cut(line, " ")
		if !cut || !isObjectID(id) || ref == "" {
			return false
		}
		if want[ref] {
			listed[ref] = true
		}
	}
	return sc.Err() == nil
}

// validRefName is a conservative form of git's check-ref-format for a full
// ref name: a name it rejects may still be one git accepts, never the other
// way around.
func validRefName(name string) bool {
	if name == "" || name == "@" || strings.HasSuffix(name, ".") ||
		strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return false
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f || strings.ContainsRune(" ~^:?*[\\", c) {
			return false
		}
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}
