package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Per-account harness profiles (#520): an account maps a catalog harness,
// by its primary command, to an absolute folder. When gitbox launches that
// harness from one of the account's clones, it sets the harness's config
// folder variable (Tool.ConfigDirVar) to the folder. Profiles hold folder
// paths only, never a secret.

// ProfileIssue says what is wrong with a stored profile folder on this
// host. Empty means nothing is.
type ProfileIssue string

const (
	// IssueMissing: the folder does not exist. A launch still sets the
	// variable; the harness may create the folder or report it.
	IssueMissing ProfileIssue = "missing"
	// IssueInvalid: the stored value is not an absolute folder (a
	// hand-edited config), or it names a file. A launch refuses it.
	IssueInvalid ProfileIssue = "invalid"
)

// ErrProfileInvalid marks a profile value that is refused.
var ErrProfileInvalid = errors.New("invalid harness profile")

// checkFolder reports the issue of one stored folder on this host.
func checkFolder(folder string) ProfileIssue {
	if folder == "" || strings.ContainsAny(folder, "\x00\r\n") || !filepath.IsAbs(folder) {
		return IssueInvalid
	}
	info, err := os.Stat(folder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return IssueMissing
	case err != nil:
		return ""
	case !info.IsDir():
		return IssueInvalid
	}
	return ""
}

// NormalizeProfiles validates the profiles an account editor submits and
// returns them cleaned: empty values are dropped, folders are cleaned, and
// an empty result is nil so the key disappears from the config. It refuses
// a key that is not a catalog harness with a config folder variable, a
// value that is not an absolute path of this host, and a path that exists
// but is not a folder. A folder that does not exist yet is accepted.
func NormalizeProfiles(in map[string]string) (map[string]string, error) {
	var out map[string]string
	for _, key := range slices.Sorted(maps.Keys(in)) {
		folder := strings.TrimSpace(in[key])
		if folder == "" {
			continue
		}
		tool, ok := ProfileTool(key)
		if !ok {
			return nil, fmt.Errorf("%w: %q is not an AI harness that takes a configuration folder", ErrProfileInvalid, key)
		}
		if strings.ContainsAny(in[key], "\x00\r\n") || !filepath.IsAbs(folder) {
			return nil, fmt.Errorf("%w: the %s folder must be an absolute path", ErrProfileInvalid, tool.Name)
		}
		folder = filepath.Clean(folder)
		if checkFolder(folder) == IssueInvalid {
			return nil, fmt.Errorf("%w: the %s folder is a file, not a folder", ErrProfileInvalid, tool.Name)
		}
		if out == nil {
			out = map[string]string{}
		}
		out[key] = folder
	}
	return out, nil
}

// ProfileIssues reports, for each stored profile of an account, what is
// wrong with its folder on this host. Profiles without an issue are left
// out; nil means none has one. A key the catalog does not know is invalid.
func ProfileIssues(profiles map[string]string) map[string]ProfileIssue {
	var out map[string]ProfileIssue
	for key, folder := range profiles {
		issue := checkFolder(folder)
		if _, ok := ProfileTool(key); !ok {
			issue = IssueInvalid
		}
		if issue == "" {
			continue
		}
		if out == nil {
			out = map[string]ProfileIssue{}
		}
		out[key] = issue
	}
	return out
}

// ProfileVar is the one environment variable a profile adds to a harness
// launch.
type ProfileVar struct {
	Name   string
	Folder string
}

// ProfileEntry returns the variable and the stored folder, unchecked, that
// an account's profiles give command. ok is false when command is not a
// catalog harness with a variable or the account has no folder for it. A
// remote window uses it on the host's profiles and checks the folder as a
// path of the host itself.
func ProfileEntry(profiles map[string]string, command string) (tool Tool, folder string, ok bool) {
	if len(profiles) == 0 {
		return Tool{}, "", false
	}
	tool, ok = ToolForCommand(command)
	if !ok || tool.ConfigDirVar == "" {
		return Tool{}, "", false
	}
	folder = profiles[tool.Command]
	if folder == "" {
		return Tool{}, "", false
	}
	return tool, folder, true
}

// ProfileFor returns the variable to set when command is launched on this
// host for an account with these profiles. ok is false when there is none:
// the launch then keeps the environment unchanged. A stored value that is
// not an absolute path of this host is an error, so a launch never runs the
// harness as the default account by accident. A missing folder is not an
// error.
func ProfileFor(profiles map[string]string, command string) (ProfileVar, bool, error) {
	tool, folder, ok := ProfileEntry(profiles, command)
	if !ok {
		return ProfileVar{}, false, nil
	}
	if strings.ContainsAny(folder, "\x00\r\n") || !filepath.IsAbs(folder) {
		return ProfileVar{}, false, fmt.Errorf("%w: the %s folder of this account is not an absolute path; fix it in the account settings", ErrProfileInvalid, tool.Name)
	}
	return ProfileVar{Name: tool.ConfigDirVar, Folder: folder}, true, nil
}
