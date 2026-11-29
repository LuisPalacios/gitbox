package git

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// gitDir returns the git directory of the clone at repoPath: its .git
// folder, or the folder a .git file points at (a linked worktree). It reads
// files only.
func gitDir(repoPath string) (string, error) {
	dir := filepath.Join(repoPath, ".git")
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return dir, nil
	}
	pointer, err := os.ReadFile(dir)
	if err != nil {
		return "", err
	}
	target, ok := strings.CutPrefix(strings.TrimSpace(string(pointer)), "gitdir: ")
	if !ok || target == "" {
		return "", errors.New("invalid Git directory")
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(repoPath, target)
	}
	return target, nil
}

// errNoCommonDir reports a git directory without a commondir file: it is
// the common directory itself.
var errNoCommonDir = errors.New("no common directory link")

// linkedCommonDir returns the directory that the linked worktree whose git
// directory is gitdir shares with its main clone: the target of
// <gitdir>/commondir, joined to gitdir when relative. It returns
// errNoCommonDir when that file does not exist. It reads files only.
func linkedCommonDir(gitdir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", errNoCommonDir
	}
	if err != nil {
		return "", err
	}
	common := strings.TrimSpace(string(data))
	if common == "" {
		return "", errors.New("invalid common directory")
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitdir, common)
	}
	return filepath.Clean(common), nil
}

// commonDir returns the directory where a clone keeps what its worktrees
// share (config, packed-refs, refs/heads, refs/remotes): the commondir
// target of a linked worktree, or gitdir itself. It reads files only.
func commonDir(gitdir string) (string, error) {
	common, err := linkedCommonDir(gitdir)
	if errors.Is(err, errNoCommonDir) {
		return gitdir, nil
	}
	return common, err
}

// isObjectID reports whether s is a full object name in lowercase hex,
// SHA-1 or SHA-256.
func isObjectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
