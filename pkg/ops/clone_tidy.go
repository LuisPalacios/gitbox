package ops

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// Tidying clones (#635). A clone adopted from elsewhere keeps its place in
// an override: a whole-path clone_folder, an id_folder, or a ../ path.
// Tidying moves it into its account's folder, at the standard layout
// <root>/<folder>/<org>/<repo> under its own root, and drops the override.
// The disk moves first and the config is saved after it, so a failure
// leaves the config pointing where the clone is. Reconcile re-links a
// clone whose move finished but whose save did not.

// CloneTidy is one clone outside its account's folder.
type CloneTidy struct {
	Source, Repo string
	From, To     string
	// Reason is the fixed folder code that keeps the clone where it is,
	// or "" when it can move.
	Reason string
}

// CloneTidyResult is what tidying one clone did. Code is "" when the
// clone moved, FolderWorktrees when it moved but some of its linked
// worktrees were not reconnected, and another folder code when it stayed.
type CloneTidyResult struct {
	Source string `json:"source"`
	Repo   string `json:"repo"`
	Code   string `json:"code,omitempty"`
}

// OutsideFolder lists, as "source/repo", the tracked clones that live
// outside their account's folder and could be tidied into it.
func OutsideFolder(cfg *config.Config) []string {
	var out []string
	for _, c := range outsideClones(cfg, "") {
		out = append(out, c.Source+"/"+c.Repo)
	}
	return out
}

// PlanCloneTidy lists the clones of the account that live outside its
// folder, each with its destination and the reason it cannot move, if
// any. refs ("source/repo") narrows the list; empty means all of them. It
// reads the disk but changes nothing.
func PlanCloneTidy(cfg *config.Config, accountKey string, refs []string) []CloneTidy {
	var out []CloneTidy
	for _, c := range outsideClones(cfg, accountKey) {
		if len(refs) > 0 && !containsRef(refs, c.Source, c.Repo) {
			continue
		}
		c.Reason = tidyReason(cfg, c)
		out = append(out, c)
	}
	return out
}

// TidyClones moves the account's clones named by refs (all of them when
// empty) into the account folder, one at a time, and reports each one.
// owner.Commit saves the config after each move; owner.Quiesce, when set,
// refuses a clone the owner's own Git work still uses.
func TidyClones(ctx context.Context, cfg *config.Config, accountKey string, refs []string, owner TransitionOwner) []CloneTidyResult {
	if len(refs) == 0 {
		for _, c := range outsideClones(cfg, accountKey) {
			refs = append(refs, c.Source+"/"+c.Repo)
		}
	}
	results := make([]CloneTidyResult, 0, len(refs))
	for _, ref := range refs {
		sk, rk := splitRef(cfg, ref)
		res := CloneTidyResult{Source: sk, Repo: rk}
		if ctx.Err() != nil {
			res.Code = FolderFailed
			results = append(results, res)
			continue
		}
		var saved *config.Config
		saved, res.Code = tidyOne(ctx, cfg, accountKey, sk, rk, owner)
		if saved != nil {
			cfg = saved
		}
		results = append(results, res)
	}
	return results
}

// tidyOne moves one clone and saves the config. It returns the saved
// config, when there is one, and the clone's code.
func tidyOne(ctx context.Context, cfg *config.Config, accountKey, sk, rk string, owner TransitionOwner) (*config.Config, string) {
	src, ok := cfg.Sources[sk]
	if !ok || src.Account != accountKey {
		return nil, FolderUnavailable
	}
	if _, ok := src.Repos[rk]; !ok {
		return nil, FolderUnavailable
	}
	c, qualifies := tidyCandidate(cfg, status.ComputeNesting(cfg), sk, rk)
	if !qualifies {
		if c.From == "" {
			return nil, "" // Already inside the account folder.
		}
		if !resumable(c) {
			return nil, FolderUnavailable
		}
		// A move finished whose save did not: save it now.
		return commitTidy(cfg, c, owner)
	}
	if reason := tidyReason(cfg, c); reason != "" {
		return nil, reason
	}
	if owner.Quiesce != nil {
		release, err := owner.Quiesce(ctx, c.From)
		if err != nil {
			return nil, FolderInUse
		}
		defer release()
	}
	quiet, cancel := context.WithTimeout(ctx, cloneQuietTimeout)
	defer cancel()
	release, err := git.Fence(quiet, c.From)
	if err != nil {
		return nil, FolderInUse
	}
	defer release()

	parent := filepath.Dir(c.To)
	created := firstMissing(parent)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, moveCode(err)
	}
	// Rename replaces an empty folder on Unix; never let it.
	if _, err := os.Lstat(c.To); !errors.Is(err, fs.ErrNotExist) {
		removeCreated(parent, created)
		return nil, FolderExists
	}
	if err := os.Rename(c.From, c.To); err != nil {
		removeCreated(parent, created)
		return nil, moveCode(err)
	}
	code := ""
	move := []FolderMove{{From: c.From, To: c.To}}
	for _, moved := range movedClones(cfg, move) {
		if err := repairMovedWorktrees(ctx, moved.to, move); err != nil {
			code = FolderWorktrees
		}
	}
	saved, commitCode := commitTidy(cfg, c, owner)
	if commitCode != "" {
		return saved, commitCode
	}
	removeEmptyParents(cfg, filepath.Dir(c.From), c.To)
	return saved, code
}

// commitTidy points the config at the clone's standard place, together
// with the paths it keeps inside the moved clone.
func commitTidy(cfg *config.Config, c CloneTidy, owner TransitionOwner) (*config.Config, string) {
	saved, err := owner.Commit(func(current *config.Config) error {
		src, ok := current.Sources[c.Source]
		if !ok {
			return config.ErrNotFound
		}
		repo, ok := src.Repos[c.Repo]
		if !ok {
			return errTidyChanged
		}
		// A reconcile pass between the move and the save may already have
		// re-linked the clone at its new place.
		if path := status.RepoPath(current, c.Source, c.Repo, repo); !config.SamePath(path, c.From) && !config.SamePath(path, c.To) {
			return errTidyChanged
		}
		relocateConfigPaths(current, []FolderMove{{From: c.From, To: c.To}})
		src = current.Sources[c.Source]
		src.Repos[c.Repo] = standardRepo(current, c.Source, src.Repos[c.Repo])
		current.Sources[c.Source] = src
		return nil
	})
	if err != nil {
		return nil, FolderFailed
	}
	return saved, ""
}

var errTidyChanged = errors.New("the clone's settings changed during the move")

// outsideClones lists the clones, of one account or of all when
// accountKey is "", that live outside their account's folder.
func outsideClones(cfg *config.Config, accountKey string) []CloneTidy {
	nesting := status.ComputeNesting(cfg)
	var out []CloneTidy
	for _, sk := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[sk]
		if accountKey != "" && src.Account != accountKey {
			continue
		}
		for _, rk := range src.OrderedRepoKeys() {
			if c, ok := tidyCandidate(cfg, nesting, sk, rk); ok {
				out = append(out, c)
			}
		}
	}
	return out
}

// tidyCandidate reports whether a clone lives outside its account's
// folder and could move into it: it is on disk, its root is online, and
// it is neither a container nor nested in one. A clone that does not
// qualify still returns its paths when it lies outside the folder, or an
// empty From when it lies inside.
func tidyCandidate(cfg *config.Config, nesting status.Nesting, sk, rk string) (CloneTidy, bool) {
	src := cfg.Sources[sk]
	repo := src.Repos[rk]
	c := CloneTidy{Source: sk, Repo: rk}
	root := cfg.RepoRoot(sk, repo)
	if root == "" {
		return c, false
	}
	from := status.RepoPath(cfg, sk, rk, repo)
	folder := filepath.Join(root, src.EffectiveFolder(sk))
	if _, inside := relUnder(folder, from); inside {
		return c, false
	}
	c.From = from
	c.To = config.ResolveRepoPath(root, src.EffectiveFolder(sk), rk, standardRepo(cfg, sk, repo))
	if repo.Container {
		return c, false
	}
	if _, nested := nesting.ParentOf[status.RepoRef{Source: sk, Repo: rk}]; nested {
		return c, false
	}
	if !status.RootOnline(root) || !isDir(from) {
		return c, false
	}
	return c, true
}

// standardRepo is repo without the overrides that move it out of the
// standard layout. A root naming its source's own root goes too; another
// root stays, as the clone's destination lies there.
func standardRepo(cfg *config.Config, sk string, repo config.Repo) config.Repo {
	repo.CloneFolder = ""
	repo.IdFolder = ""
	if repo.Root != "" && config.SameRoot(config.ExpandTilde(repo.Root), cfg.SourceRoot(sk)) {
		repo.Root = ""
	}
	return repo
}

// tidyReason returns the fixed code that keeps a clone where it is, or "".
func tidyReason(cfg *config.Config, c CloneTidy) string {
	from, err := os.Lstat(c.From)
	if err != nil || from.Mode()&os.ModeSymlink != 0 || !from.IsDir() {
		return FolderUnavailable
	}
	// A .git file makes the clone a linked worktree of another one, which
	// a plain rename would disconnect.
	if gitDir, err := os.Lstat(filepath.Join(c.From, ".git")); err == nil && !gitDir.IsDir() {
		return FolderUnavailable
	}
	if _, inside := relUnder(c.From, c.To); inside {
		return FolderUnavailable
	}
	if _, err := os.Lstat(c.To); err == nil {
		return FolderExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return FolderUnavailable
	}
	for _, sk := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[sk]
		for rk, repo := range src.Repos {
			if (sk != c.Source || rk != c.Repo) && config.SamePath(status.RepoPath(cfg, sk, rk, repo), c.To) {
				return FolderExists // Another tracked clone has that place.
			}
		}
	}
	dest := filepath.Dir(c.To)
	for {
		info, err := os.Stat(dest)
		if err == nil {
			if !sameVolume(from, info) {
				return FolderOtherVolume
			}
			return ""
		}
		if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(dest) == dest {
			return FolderUnavailable
		}
		dest = filepath.Dir(dest)
	}
}

// resumable reports a clone whose move finished but whose config still
// names its old place.
func resumable(c CloneTidy) bool {
	if _, err := os.Lstat(c.From); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err := os.Lstat(filepath.Join(c.To, ".git"))
	return err == nil
}

// firstMissing returns the outermost folder of dir that does not exist
// yet, or "" when dir exists.
func firstMissing(dir string) string {
	missing := ""
	for {
		if _, err := os.Lstat(dir); err == nil || !errors.Is(err, fs.ErrNotExist) {
			return missing
		}
		missing = dir
		parent := filepath.Dir(dir)
		if parent == dir {
			return missing
		}
		dir = parent
	}
}

// removeCreated removes the empty folders a failed move created, from dir
// up to created.
func removeCreated(dir, created string) {
	if created == "" {
		return
	}
	for {
		if os.Remove(dir) != nil || config.SamePath(dir, created) {
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}

// removeEmptyParents removes dir and its parents while they are empty. It
// stops at the home folder, at a clone root, at the top of the volume and
// at a folder that holds keep. os.Remove never removes a folder that still
// holds something.
func removeEmptyParents(cfg *config.Config, dir, keep string) {
	home, _ := os.UserHomeDir()
	for {
		parent := filepath.Dir(dir)
		if parent == dir || (home != "" && config.SamePath(dir, home)) || isCloneRoot(cfg, dir) {
			return
		}
		if _, holds := relUnder(dir, keep); holds {
			return
		}
		if os.Remove(dir) != nil {
			return
		}
		dir = parent
	}
}

func isCloneRoot(cfg *config.Config, dir string) bool {
	if cfg.HasRoot(dir) {
		return true
	}
	for sk, src := range cfg.Sources {
		if config.SameRoot(cfg.SourceRoot(sk), dir) {
			return true
		}
		for _, repo := range src.Repos {
			if repo.Root != "" && config.SameRoot(config.ExpandTilde(repo.Root), dir) {
				return true
			}
		}
	}
	return false
}

// splitRef splits "source/repo" at the source key the config holds; repo
// keys carry a slash of their own.
func splitRef(cfg *config.Config, ref string) (string, string) {
	for sk := range cfg.Sources {
		if rk, ok := strings.CutPrefix(ref, sk+"/"); ok {
			if _, exists := cfg.Sources[sk].Repos[rk]; exists {
				return sk, rk
			}
		}
	}
	sk, rk, _ := strings.Cut(ref, "/")
	return sk, rk
}

func containsRef(refs []string, sk, rk string) bool {
	for _, ref := range refs {
		if ref == sk+"/"+rk {
			return true
		}
	}
	return false
}
