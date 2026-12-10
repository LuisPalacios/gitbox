package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Worktree is one linked worktree of a clone, as git worktree list
// reports it (#521). It holds no text git wrote for a person, such as a
// lock or prune reason.
type Worktree struct {
	// Path is the worktree's folder, in the platform's form.
	Path string
	// Branch is the checked-out branch without refs/heads/; empty when
	// Detached.
	Branch   string
	Detached bool
	// Locked: git worktree lock protects it from pruning.
	Locked bool
	// Prunable: git found its folder or its git directory gone.
	Prunable bool
}

// HasLinkedWorktrees reports whether the clone at repoPath keeps linked
// worktrees: its .git is a folder that holds a worktrees folder. It reads
// files only, so a clone without worktrees costs no git process.
func HasLinkedWorktrees(repoPath string) bool {
	dir := filepath.Join(repoPath, ".git")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "worktrees"))
	return err == nil && info.IsDir()
}

// LinkedWorktrees lists the linked worktrees of the clone at repoPath, in
// git's order, without the main one. It runs git worktree list only when
// HasLinkedWorktrees holds and returns nil otherwise. Output it cannot
// parse is an error that carries none of that output.
func LinkedWorktrees(ctx context.Context, repoPath string) ([]Worktree, error) {
	if !HasLinkedWorktrees(repoPath) {
		return nil, nil
	}
	out, err := outputContext(ctx, repoPath, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	list, err := parseWorktreeList(out)
	if err != nil {
		gitErr := newGitErrorContext(context.Background(), "worktree", err, nil)
		gitErr.Detail = "malformed output"
		return nil, gitErr
	}
	return list, nil
}

// RepairWorktrees reconnects the clone at repoPath with its linked
// worktrees at paths, in both directions, after the clone or the worktrees
// moved (git worktree repair). Each path is the worktree's current folder.
func RepairWorktrees(ctx context.Context, repoPath string, paths []string) error {
	return runContext(ctx, repoPath, append([]string{"worktree", "repair", "--"}, paths...)...)
}

var errMalformedWorktreeList = errors.New("malformed worktree list")

// parseWorktreeList reads git worktree list --porcelain: records of
// "key value" lines separated by blank lines, each opened by a worktree
// line. The first record is the main worktree, and bare records have no
// files; both are left out. A path git quoted and that does not unquote is
// skipped.
func parseWorktreeList(out string) ([]Worktree, error) {
	var list []Worktree
	var cur *Worktree
	first, bare, skip := true, false, false
	flush := func() {
		if cur != nil && !first && !bare && !skip {
			list = append(list, *cur)
		}
		if cur != nil {
			first = false
		}
		cur, bare, skip = nil, false, false
	}
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			flush()
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			flush()
			cur = &Worktree{}
			path, ok := worktreePath(value)
			if !ok {
				skip = true
			}
			cur.Path = path
			continue
		}
		if cur == nil {
			return nil, errMalformedWorktreeList
		}
		switch key {
		case "HEAD":
			if value != "" && !isObjectID(value) {
				return nil, errMalformedWorktreeList
			}
		case "branch":
			name, ok := strings.CutPrefix(value, "refs/heads/")
			if !ok || name == "" {
				name = value
			}
			cur.Branch = name
		case "detached":
			cur.Detached = true
		case "bare":
			bare = true
		case "locked":
			cur.Locked = true
		case "prunable":
			cur.Prunable = true
		}
	}
	flush()
	return list, nil
}

// worktreePath turns the value of a worktree line into a folder path:
// unquoted when git quoted it, in the platform's form.
func worktreePath(value string) (string, bool) {
	if strings.HasPrefix(value, `"`) {
		unquoted, err := strconv.Unquote(value)
		if err != nil {
			return "", false
		}
		value = unquoted
	}
	if value == "" {
		return "", false
	}
	return filepath.Clean(filepath.FromSlash(value)), true
}

// FolderMissing reports whether path is gone. Any other error reading it
// counts as present: the caller then asks git, which says what is wrong.
func FolderMissing(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}
