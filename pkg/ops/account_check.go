package ops

import (
	"path/filepath"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// AccountFolderState is an account folder in one clone root.
type AccountFolderState struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
}

// AccountLocation says where an account's clones live, for Account check
// (#635).
type AccountLocation struct {
	// Folders lists the account folder in its sources' own roots, and in
	// any other root where it exists.
	Folders []AccountFolderState `json:"folders"`
	// Inside counts the clones on disk inside the account folder.
	Inside int `json:"inside"`
	// Outside counts the clones outside the folder that Tidy up can move.
	Outside int `json:"outside"`
	// Blocked counts the clones outside the folder that Tidy up would move
	// but cannot now: something is at the destination, the destination is
	// on another volume, or Gitbox cannot inspect the clone.
	Blocked int `json:"blocked"`
	// Stay counts the clones outside the folder that stay where they are:
	// containers and the clones nested in them.
	Stay int `json:"stay"`
	// Missing counts the clones whose folder is not on disk or whose root
	// is offline.
	Missing int `json:"missing"`
}

// AccountLocations reports the account's folders and where its clones
// live. It reads the disk but changes nothing.
func AccountLocations(cfg *config.Config, accountKey string) AccountLocation {
	loc := AccountLocation{Folders: []AccountFolderState{}}
	nesting := status.ComputeNesting(cfg)
	for _, sk := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[sk]
		if src.Account != accountKey {
			continue
		}
		loc.addFolders(cfg, sk)
		for _, rk := range src.OrderedRepoKeys() {
			c, movable := tidyCandidate(cfg, nesting, sk, rk)
			repo := src.Repos[rk]
			root := cfg.RepoRoot(sk, repo)
			switch {
			case movable && tidyReason(cfg, c) != "":
				loc.Blocked++
			case movable:
				loc.Outside++
			case root == "" || !status.RootOnline(root) || !isDir(status.RepoPath(cfg, sk, rk, repo)):
				loc.Missing++
			case c.From == "":
				loc.Inside++
			default:
				loc.Stay++
			}
		}
	}
	return loc
}

// addFolders adds the source's folder in its own root, and in every other
// root where it exists, once each.
func (loc *AccountLocation) addFolders(cfg *config.Config, sk string) {
	own := cfg.SourceRoot(sk)
	src := cfg.Sources[sk]
	folder := src.EffectiveFolder(sk)
	for _, root := range folderRoots(cfg, sk) {
		path := filepath.Join(root, folder)
		exists := isDir(path)
		if !exists && !config.SameRoot(root, filepath.Clean(config.ExpandTilde(own))) {
			continue
		}
		seen := false
		for _, f := range loc.Folders {
			if config.SamePath(f.Path, path) {
				seen = true
				break
			}
		}
		if !seen {
			loc.Folders = append(loc.Folders, AccountFolderState{Path: path, Exists: exists})
		}
	}
}
