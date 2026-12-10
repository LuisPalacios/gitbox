package ops

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// Account folders (#634). A new account's clones go to <root>/<account
// key>, so the folder starts with the account's name. Renaming the account
// renames that folder in every root where it exists and points every path
// gitbox keeps at the new place, so the folder keeps carrying the name.
// A folder the config names explicitly stays as it is.

// Fixed codes of a folder step. They reach the window as they are, so
// they never carry a path or an error text.
const (
	FolderExists      = "exists"      // the destination is already there
	FolderOtherVolume = "otherVolume" // the folder is a mount point or on another volume
	FolderUnavailable = "unavailable" // the folder could not be inspected
	FolderInUse       = "inUse"       // a program or a Git operation holds the folder
	FolderFailed      = "failed"
	FolderWorktrees   = "worktrees" // a moved clone's linked worktrees were not repaired
)

// folderRenameSuffix names the intermediate folder of a rename that only
// changes letter case, so an interrupted one can be finished.
const folderRenameSuffix = ".gitbox-rename"

// FolderMove is one account folder that moves, in one clone root.
type FolderMove struct {
	From, To string
	// Resume is the intermediate folder an interrupted case-only rename
	// left behind; the move finishes it.
	Resume string `json:"-"`
	// CaseOnly: From and To name the same folder on a volume that ignores
	// letter case.
	CaseOnly bool `json:"-"`
	// Done: an interrupted rename already moved this folder.
	Done bool `json:"-"`
}

// AccountFolderPlan is what renaming an account does to its folder.
type AccountFolderPlan struct {
	// Follows: the folder carries the account key, so it follows a new one.
	Follows bool
	// Moves are the folders that move, one per root where it exists.
	Moves []FolderMove
	// Target is the account folder after the rename, where new clones go.
	Target string
	// Clones counts the tracked clones inside the folders that move.
	Clones int
	// Conflict is the code that refuses the rename, or "".
	Conflict string
}

// PlanAccountFolder reports what renaming oldKey to newKey does to the
// account folder. It reads the disk but changes nothing. resuming accepts
// the state an interrupted rename leaves: the folder already at its new
// name, or halfway through a case-only rename.
func PlanAccountFolder(cfg *config.Config, oldKey, newKey string, resuming bool) AccountFolderPlan {
	var plan AccountFolderPlan
	sourceKey, follows := folderFollowsKey(cfg, oldKey, newKey)
	plan.Follows = follows
	if !follows || oldKey == newKey {
		// The same key changes nothing: the plan only names the folder.
		plan.Target = accountFolderPath(cfg, sourceKey, oldKey)
		return plan
	}
	root := cfg.DefaultRoot()
	if sourceKey != "" {
		root = cfg.SourceRoot(sourceKey)
	}
	plan.Target = filepath.Join(root, newKey)
	if sourceKey == "" {
		return plan // No source yet: nothing on disk carries the old name.
	}
	for key, src := range cfg.Sources {
		if key != sourceKey && strings.EqualFold(src.EffectiveFolder(key), newKey) {
			plan.Conflict = FolderExists // Another account's clones live there.
			return plan
		}
	}
	src := cfg.Sources[sourceKey]
	oldFolder := src.EffectiveFolder(sourceKey)
	for _, r := range folderRoots(cfg, sourceKey) {
		move, ok, conflict := planFolderMove(r, oldFolder, newKey, resuming)
		if conflict != "" {
			plan.Conflict = conflict
			plan.Moves = nil
			return plan
		}
		if ok {
			plan.Moves = append(plan.Moves, move)
		}
	}
	plan.Clones = len(movedClones(cfg, plan.Moves))
	return plan
}

// folderFollowsKey returns the source keyed like the account and whether
// its folder carries the account key: no folder or one equal to the key,
// shared with no other source, and a new key no source holds yet.
// Without such a source the account has no folder of its own on disk; it
// follows the key unless another source of the account decides where its
// clones go.
func folderFollowsKey(cfg *config.Config, oldKey, newKey string) (string, bool) {
	src, ok := cfg.Sources[oldKey]
	if !ok || src.Account != oldKey {
		for _, sk := range cfg.OrderedSourceKeys() {
			if cfg.Sources[sk].Account == oldKey {
				return sk, false
			}
		}
		return "", true
	}
	if src.Folder != "" && src.Folder != oldKey {
		return oldKey, false
	}
	if _, occupied := cfg.Sources[newKey]; occupied && newKey != oldKey {
		return oldKey, false
	}
	for key, other := range cfg.Sources {
		if key != oldKey && strings.EqualFold(other.EffectiveFolder(key), oldKey) {
			return oldKey, false
		}
	}
	return oldKey, true
}

func accountFolderPath(cfg *config.Config, sourceKey, accountKey string) string {
	if sourceKey == "" {
		return filepath.Join(cfg.DefaultRoot(), accountKey)
	}
	src := cfg.Sources[sourceKey]
	return filepath.Join(cfg.SourceRoot(sourceKey), src.EffectiveFolder(sourceKey))
}

// folderRoots returns every clone root where the source's folder may
// exist: the configured roots and the roots its repos pin, expanded and
// without repeats.
func folderRoots(cfg *config.Config, sourceKey string) []string {
	var roots []string
	add := func(r string) {
		if r == "" {
			return
		}
		r = filepath.Clean(config.ExpandTilde(r))
		for _, seen := range roots {
			if config.SameRoot(seen, r) {
				return
			}
		}
		roots = append(roots, r)
	}
	add(cfg.SourceRoot(sourceKey))
	for _, r := range cfg.Global.Roots {
		add(r)
	}
	for _, repo := range cfg.Sources[sourceKey].Repos {
		add(repo.Root)
	}
	return roots
}

// planFolderMove decides the move of <root>/<oldFolder> to <root>/<newKey>.
// ok is false when nothing moves in this root.
func planFolderMove(root, oldFolder, newKey string, resuming bool) (move FolderMove, ok bool, conflict string) {
	move = FolderMove{From: filepath.Join(root, oldFolder), To: filepath.Join(root, newKey)}
	from, fromErr := os.Lstat(move.From)
	to, toErr := os.Lstat(move.To)
	if fromErr != nil && !errors.Is(fromErr, fs.ErrNotExist) || toErr != nil && !errors.Is(toErr, fs.ErrNotExist) {
		return move, false, FolderUnavailable
	}
	if fromErr != nil {
		temp := move.To + folderRenameSuffix
		switch {
		case toErr == nil && resuming:
			move.Done = true
			return move, true, ""
		case toErr == nil:
			return move, false, FolderExists
		case resuming && isDir(temp):
			move.Resume = temp
			return move, true, ""
		}
		return move, false, "" // The account has no folder in this root.
	}
	if !isDir(move.From) {
		return move, false, "" // Not a folder: no clone can live in it.
	}
	if toErr == nil {
		if !os.SameFile(from, to) {
			return move, false, FolderExists
		}
		// One folder under two spellings: the volume ignores case.
		switch name := entryName(root, newKey); {
		case name == newKey:
			move.Done = true
			return move, true, ""
		case name == "":
			return move, false, FolderUnavailable
		}
		move.CaseOnly = true
	}
	if from.Mode()&os.ModeSymlink == 0 {
		parent, err := os.Stat(root)
		if err != nil {
			return move, false, FolderUnavailable
		}
		if !sameVolume(from, parent) {
			return move, false, FolderOtherVolume
		}
	}
	return move, true, ""
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// entryName returns the spelling the directory holds for name, ignoring
// case, or "" when it cannot tell.
func entryName(dir, name string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	match := ""
	for _, e := range entries {
		if e.Name() == name {
			return name
		}
		if strings.EqualFold(e.Name(), name) {
			match = e.Name()
		}
	}
	return match
}

// movedClone is a tracked clone inside a folder that moves.
type movedClone struct {
	ref      string
	from, to string
}

// movedClones lists the tracked clones, of any account, that live inside
// the folders that move.
func movedClones(cfg *config.Config, moves []FolderMove) []movedClone {
	var out []movedClone
	for _, sk := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[sk]
		for _, rk := range src.OrderedRepoKeys() {
			path := status.RepoPath(cfg, sk, rk, src.Repos[rk])
			for _, m := range moves {
				moved, ok := relocate(path, m.From, m.To)
				if !ok && m.Done {
					// A re-link may already name the clone at its new place.
					moved, ok = relocate(path, m.To, m.To)
				}
				if ok {
					out = append(out, movedClone{ref: sk + "/" + rk, from: path, to: moved})
					break
				}
			}
		}
	}
	return out
}

// FolderQuiesce refuses a folder that the owner's own work, such as a
// fetch or a clone, still uses, and keeps new work out until release runs.
// The move itself stops gitbox's git commands in the folder.
type FolderQuiesce func(ctx context.Context, folder string) (release func(), err error)

// ErrFolderBusy reports a clone or a folder within it that a Git operation
// of gitbox is still using.
var ErrFolderBusy = errors.New("a Git operation is still using the folder")

// moveAccountFolders moves the planned folders and repairs the linked
// worktrees of the clones they hold. It returns the code of the first
// failed move, and the clones whose worktrees it could not repair. A move
// that already happened is skipped, so a retry finishes the work.
func moveAccountFolders(ctx context.Context, cfg *config.Config, plan AccountFolderPlan, quiesce FolderQuiesce) (string, []string) {
	for _, m := range plan.Moves {
		if m.Done {
			continue
		}
		if code := moveFolder(ctx, m, quiesce); code != "" {
			return code, nil
		}
	}
	var unrepaired []string
	for _, c := range movedClones(cfg, plan.Moves) {
		if err := repairMovedWorktrees(ctx, c.to, plan.Moves); err != nil {
			unrepaired = append(unrepaired, c.ref)
		}
	}
	return "", unrepaired
}

func moveFolder(ctx context.Context, m FolderMove, quiesce FolderQuiesce) string {
	held := m.From
	if m.Resume != "" {
		held = m.Resume
	}
	if quiesce != nil {
		release, err := quiesce(ctx, held)
		if err != nil {
			return FolderInUse
		}
		defer release()
	}
	// Stop gitbox's own git commands in the folder first: Windows cannot
	// rename a folder that a process works in.
	quiet, cancel := context.WithTimeout(ctx, cloneQuietTimeout)
	defer cancel()
	release, err := git.Fence(quiet, held)
	if err != nil {
		return FolderInUse
	}
	defer release()
	switch {
	case m.Resume != "":
		return moveCode(os.Rename(m.Resume, m.To))
	case m.CaseOnly:
		temp := m.To + folderRenameSuffix
		if _, err := os.Lstat(temp); !errors.Is(err, fs.ErrNotExist) {
			return FolderExists
		}
		if code := moveCode(os.Rename(m.From, temp)); code != "" {
			return code
		}
		return moveCode(os.Rename(temp, m.To))
	}
	// Rename replaces an empty folder on Unix; never let it.
	if _, err := os.Lstat(m.To); !errors.Is(err, fs.ErrNotExist) {
		return FolderExists
	}
	return moveCode(os.Rename(m.From, m.To))
}

func moveCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, syscall.EXDEV):
		return FolderOtherVolume
	case errors.Is(err, fs.ErrExist), errors.Is(err, syscall.ENOTEMPTY):
		return FolderExists
	case errors.Is(err, ErrFolderBusy), transientRemoveError(err), errors.Is(err, syscall.EBUSY):
		return FolderInUse
	}
	return FolderFailed
}

// repairMovedWorktrees reconnects a moved clone with its linked worktrees.
// A worktree inside a folder that moved is looked up at its new place.
func repairMovedWorktrees(ctx context.Context, clone string, moves []FolderMove) error {
	if !git.HasLinkedWorktrees(clone) {
		return nil
	}
	list, err := git.LinkedWorktrees(ctx, clone)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(list))
	for _, w := range list {
		path := w.Path
		for _, m := range moves {
			if moved, ok := relocate(path, m.From, m.To); ok {
				path = moved
				break
			}
		}
		if isDir(path) {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return git.RepairWorktrees(ctx, clone, paths)
}

// relocateConfigPaths points the paths the config keeps inside a moved
// folder at the folder's new place: whole-path clone folders, pinned roots
// and ignored clones. A path keeps its home-relative spelling.
func relocateConfigPaths(cfg *config.Config, moves []FolderMove) {
	move := func(p string) (string, bool) {
		for _, m := range moves {
			if moved, ok := relocate(config.ExpandTilde(p), m.From, m.To); ok {
				return keepHomeSpelling(p, moved), true
			}
		}
		return p, false
	}
	for sk, src := range cfg.Sources {
		if moved, ok := move(src.Root); ok && src.Root != "" {
			src.Root = moved
		}
		for rk, repo := range src.Repos {
			if moved, ok := move(repo.Root); ok && repo.Root != "" {
				repo.Root = moved
			}
			if whole := wholeCloneFolder(cfg, sk, repo); whole != "" {
				if moved, ok := move(whole); ok {
					repo.CloneFolder = keepHomeSpelling(repo.CloneFolder, config.ExpandTilde(moved))
				}
			}
			src.Repos[rk] = repo
		}
		cfg.Sources[sk] = src
	}
	for i, p := range cfg.Global.IgnoredClones {
		if moved, ok := move(p); ok {
			cfg.Global.IgnoredClones[i] = moved
		}
	}
}

// dropRedundantCloneFolders clears a whole-path clone folder of the source
// that names the clone's standard place, as one a re-link wrote while the
// folder had moved but the config still had the old name.
func dropRedundantCloneFolders(cfg *config.Config, sourceKey string) {
	src, ok := cfg.Sources[sourceKey]
	if !ok {
		return
	}
	for rk, repo := range src.Repos {
		whole := wholeCloneFolder(cfg, sourceKey, repo)
		if whole == "" {
			continue
		}
		plain := repo
		plain.CloneFolder = ""
		standard := config.ResolveRepoPath(cfg.RepoRoot(sourceKey, plain), src.EffectiveFolder(sourceKey), rk, plain)
		if rel, ok := relUnder(standard, whole); ok && rel == "." {
			repo.CloneFolder = ""
			src.Repos[rk] = repo
		}
	}
	cfg.Sources[sourceKey] = src
}

// wholeCloneFolder returns the absolute path a clone folder names when it
// replaces the whole clone path (absolute, ~ or ../), or "".
func wholeCloneFolder(cfg *config.Config, sourceKey string, repo config.Repo) string {
	cf := repo.CloneFolder
	switch {
	case cf == "":
		return ""
	case strings.HasPrefix(cf, "../"):
		return filepath.Join(cfg.RepoRoot(sourceKey, repo), cf)
	}
	if expanded := config.ExpandTilde(cf); filepath.IsAbs(expanded) || strings.HasPrefix(cf, "~") {
		return expanded
	}
	return ""
}

// keepHomeSpelling writes moved as ~/… when the original was written that
// way and moved stays inside the home folder.
func keepHomeSpelling(original, moved string) string {
	if !strings.HasPrefix(original, "~") {
		return moved
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return moved
	}
	if rel, ok := relUnder(home, moved); ok {
		if rel == "." {
			return "~"
		}
		return "~" + string(filepath.Separator) + rel
	}
	return moved
}

// relocate returns path with its from prefix replaced by to, when path is
// from or lies inside it. from also matches with its parent's links
// resolved, as git writes worktree paths.
func relocate(path, from, to string) (string, bool) {
	for _, spelling := range spellings(from) {
		if rel, ok := relUnder(spelling, path); ok {
			return filepath.Join(to, rel), true
		}
	}
	return path, false
}

// spellings returns p and, when it differs, p with its parent's symbolic
// links resolved. The parent is a clone root, which outlives the move.
func spellings(p string) []string {
	parent, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return []string{p}
	}
	if real := filepath.Join(parent, filepath.Base(p)); real != p {
		return []string{p, real}
	}
	return []string{p}
}

// relUnder returns path relative to dir when path is dir or inside it. It
// compares the spelling only, ignoring case where the platform does, so it
// gives the same answer before and after the folder moves.
func relUnder(dir, path string) (string, bool) {
	if dir == "" || path == "" {
		return "", false
	}
	d, p := filepath.Clean(dir), filepath.Clean(path)
	same := func(a, b string) bool { return a == b }
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		same = strings.EqualFold
	}
	if same(d, p) {
		return ".", true
	}
	prefix := strings.TrimSuffix(d, string(filepath.Separator)) + string(filepath.Separator)
	if len(p) > len(prefix) && same(p[:len(prefix)], prefix) {
		return p[len(prefix):], true
	}
	return "", false
}
