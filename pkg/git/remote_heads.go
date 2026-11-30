package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// errMalformedRefs is the cause of the error for ref output this package
// cannot read.
var errMalformedRefs = errors.New("malformed ref output")

// LastFetchTime returns when a fetch last wrote the clone's FETCH_HEAD, the
// on-disk evidence of its last fetch that survives restarts. It returns the
// zero time and no error when the clone has never been fetched (git clone
// does not write FETCH_HEAD). It reads files only.
//
// It is the time of the last fetch of any kind. gitbox's own fetch
// (FetchCapturedContext) and pull (PullQuietContext) both prune, so for
// gitbox it is also its last pruning fetch and serves as the single clock
// for the maximum fetch age; a fetch from a terminal rewrites FETCH_HEAD
// too and may not prune. A fetch with --no-write-fetch-head leaves it alone.
func LastFetchTime(repoPath string) (time.Time, error) {
	dir, err := gitDir(repoPath)
	if err != nil {
		return time.Time{}, err
	}
	info, err := os.Stat(filepath.Join(dir, "FETCH_HEAD"))
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// OriginHeads is what origin reports for its default branch and a few
// named branches.
type OriginHeads struct {
	// DefaultBranch is the branch origin's HEAD names; empty when origin
	// did not say (an empty repository, or a server without symref
	// support).
	DefaultBranch string
	// Head is the commit origin's HEAD points at; empty for an empty
	// repository.
	Head string
	// Heads maps each requested branch that origin has, and the default
	// branch, to its commit. A branch origin lacks is absent.
	Heads map[string]string
}

// QueryOriginHeads asks origin for the heads of its default branch and of
// the given branches (names without refs/heads/), with one lightweight
// network request (git ls-remote) and no fetch. It transfers no objects and
// changes nothing in the clone. Over SSH it reuses gitbox's connection to the
// server as a fetch does (sshreuse.go), but only while heal's config
// snapshot of the clone is fresh (sshMemoTTL, 5 minutes); otherwise it runs
// with today's environment.
func QueryOriginHeads(ctx context.Context, repoPath string, branches []string) (OriginHeads, error) {
	args := []string{"ls-remote", "--symref", "origin", "HEAD"}
	want := map[string]bool{"HEAD": true}
	for _, branch := range branches {
		ref := "refs/heads/" + branch
		if branch == "" || want[ref] {
			continue
		}
		want[ref] = true
		args = append(args, ref)
	}
	out, err := outputRequest(ctx, Request{Dir: repoPath, Args: args, extraEnv: sshReuseEnv(repoPath)})
	if err != nil {
		return OriginHeads{}, err
	}
	heads, err := parseOriginHeads(out, want)
	if err != nil {
		gitErr := newGitErrorContext(context.Background(), "ls-remote", err, nil)
		gitErr.Detail = "malformed output"
		return OriginHeads{}, gitErr
	}
	return heads, nil
}

// parseOriginHeads reads ls-remote --symref output. ls-remote matches its
// patterns against the tail of each ref name, so only the exact names in
// want are kept.
func parseOriginHeads(out string, want map[string]bool) (OriginHeads, error) {
	heads := OriginHeads{Heads: map[string]string{}}
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		value, name, ok := strings.Cut(line, "\t")
		if !ok || name == "" || strings.ContainsAny(name, "\t\x00") {
			return OriginHeads{}, errMalformedRefs
		}
		if !want[name] {
			continue
		}
		if target, symbolic := strings.CutPrefix(value, "ref: "); symbolic {
			branch, ok := strings.CutPrefix(target, "refs/heads/")
			if name != "HEAD" || !ok || branch == "" {
				continue // only HEAD's target names the default branch
			}
			heads.DefaultBranch = branch
			continue
		}
		if !isObjectID(value) {
			return OriginHeads{}, errMalformedRefs
		}
		if name == "HEAD" {
			heads.Head = value
		} else {
			heads.Heads[strings.TrimPrefix(name, "refs/heads/")] = value
		}
	}
	if heads.DefaultBranch != "" && heads.Head != "" {
		heads.Heads[heads.DefaultBranch] = heads.Head
	}
	return heads, nil
}

// Tracking is a clone's checked-out branch, its upstream, and origin's
// remote-tracking refs, as the clone last fetched them.
type Tracking struct {
	// Branch is the checked-out branch; empty when HEAD is detached.
	Branch string
	// Detached reports a HEAD that names a commit instead of a branch.
	Detached bool
	// Unborn reports a checked-out branch with no commit yet (a clone of
	// an empty repository). Its upstream is then unknown.
	Unborn bool
	// UpstreamRemote is the remote the branch tracks, and UpstreamRef its
	// ref on that remote (refs/heads/<name>); both empty without an
	// upstream.
	UpstreamRemote, UpstreamRef string
	// Origin maps each branch under refs/remotes/origin/ to its commit;
	// origin/HEAD is left out.
	Origin map[string]string
}

// trackingFormat prints one record per ref, its fields separated by NUL:
// the current-branch marker, the name, the commit, the symref target and
// the upstream remote and remote ref.
const trackingFormat = "--format=%(HEAD)%00%(refname)%00%(objectname)%00%(symref)%00%(upstream:remotename)%00%(upstream:remoteref)"

// ReadTracking reads the clone's branch, upstream and origin
// remote-tracking refs with one local git process. It starts no network
// request.
func ReadTracking(ctx context.Context, repoPath string) (Tracking, error) {
	out, err := localObjectOutput(ctx, repoPath, "for-each-ref", trackingFormat, "refs/heads/", "refs/remotes/origin/")
	if err != nil {
		return Tracking{}, err
	}
	tracking, current, err := parseTracking(out)
	if err != nil {
		gitErr := newGitErrorContext(context.Background(), "for-each-ref", err, nil)
		gitErr.Detail = "malformed output"
		return Tracking{}, gitErr
	}
	if current {
		return tracking, nil
	}
	// No branch is checked out with a commit: HEAD is detached, or its
	// branch is unborn. The HEAD file tells them apart without a process.
	dir, err := gitDir(repoPath)
	if err != nil {
		return Tracking{}, err
	}
	switch kind, value, ok := readLooseRef(dir, "HEAD"); {
	case !ok:
	case kind == looseObject:
		tracking.Detached = true
		return tracking, nil
	case kind == looseSymbolic:
		if branch, ok := strings.CutPrefix(value, "refs/heads/"); ok && branch != "" && branch != ".invalid" {
			tracking.Branch, tracking.Unborn = branch, true
			return tracking, nil
		}
	}
	// A missing HEAD, a reftable placeholder or anything else this reader
	// does not know.
	return Tracking{}, errMalformedRefs
}

// parseTracking reads trackingFormat output. current reports that a branch
// carried the checked-out marker.
func parseTracking(out string) (tracking Tracking, current bool, err error) {
	tracking.Origin = map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\x00")
		if len(fields) != 6 {
			return Tracking{}, false, errMalformedRefs
		}
		marker, ref, commit, symref := fields[0], fields[1], fields[2], fields[3]
		if (marker != "*" && marker != " ") || !isObjectID(commit) {
			return Tracking{}, false, errMalformedRefs
		}
		if branch, ok := strings.CutPrefix(ref, "refs/remotes/origin/"); ok {
			if branch != "" && branch != "HEAD" && symref == "" {
				tracking.Origin[branch] = commit
			}
			continue
		}
		branch, ok := strings.CutPrefix(ref, "refs/heads/")
		if !ok || branch == "" {
			return Tracking{}, false, errMalformedRefs
		}
		if marker == "*" {
			if current {
				return Tracking{}, false, errMalformedRefs
			}
			current = true
			tracking.Branch = branch
			tracking.UpstreamRemote, tracking.UpstreamRef = fields[4], fields[5]
		}
	}
	return tracking, current, nil
}
