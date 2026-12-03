package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Saving a version (#550): a commit of the files the user selected, on the
// happy path only. Gitbox never stages hunks, never amends and never skips
// hooks; anything else is handed to the terminal.

// CommitBlock names why a commit cannot run now. The window explains each
// one in a sentence (save.blocked.<reason>).
type CommitBlock string

const (
	CommitDetached         CommitBlock = "detached"
	CommitConflict         CommitBlock = "conflict"
	CommitInProgress       CommitBlock = "inProgress"
	CommitPartialStaging   CommitBlock = "partialStaging"
	CommitNothingSelected  CommitBlock = "nothingSelected"
	CommitEmptyMessage     CommitBlock = "emptyMessage"
	CommitSelectionChanged CommitBlock = "selectionChanged"
	CommitChangedSincePlan CommitBlock = "changedSincePlan"
	CommitSigning          CommitBlock = "signing"
)

// MaxCommitMessage bounds the message of a commit Gitbox makes.
const MaxCommitMessage = 64 << 10

// CommitFile is one change the save panel offers. Path is where the file
// is now; OrigPath, the path it had before a rename.
type CommitFile struct {
	Path      string `json:"path"`
	OrigPath  string `json:"origPath,omitempty"`
	Kind      string `json:"kind"` // modified, added, deleted, renamed, untracked
	Untracked bool   `json:"untracked,omitempty"`
	Staged    bool   `json:"staged,omitempty"`
}

// CommitState is what a commit would start from: the branch, the commit
// HEAD names (empty on a branch without commits yet), every change and the
// first reason the working tree refuses a commit.
type CommitState struct {
	Branch   string
	Head     string
	Upstream string
	Ahead    int
	Behind   int
	Files    []CommitFile
	Block    CommitBlock
}

// Identity is the author and committer of a commit.
type Identity struct {
	Name  string
	Email string
}

// ReadCommitState reads the working tree a commit would save. It changes
// nothing: optional locks stay off, as for every status read.
func ReadCommitState(ctx context.Context, repoPath string) (CommitState, error) {
	snap, err := readStatus(ctx, repoPath, "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return CommitState{}, err
	}
	st := CommitState{
		Branch: snap.branch.Branch, Upstream: snap.branch.Upstream,
		Ahead: snap.branch.Ahead, Behind: snap.branch.Behind, Files: []CommitFile{},
	}
	if st.Branch == "" {
		return CommitState{}, newGitErrorContext(ctx, "status", errMalformedStatus, nil)
	}
	conflicts, partial := false, false
	for _, r := range snap.records {
		switch r.kind {
		case '?':
			st.Files = append(st.Files, CommitFile{Path: r.path, Kind: "untracked", Untracked: true})
		case 'u':
			conflicts = true
		case '1', '2':
			index, work := r.xy[0], r.xy[1]
			if index != '.' && work != '.' {
				partial = true
			}
			f := CommitFile{Path: r.path, OrigPath: r.origPath, Staged: index != '.'}
			switch {
			case r.kind == '2':
				f.Kind = "renamed"
			case index == 'D' || work == 'D':
				f.Kind = "deleted"
			case index == 'A' || work == 'A':
				f.Kind = "added"
			default:
				f.Kind = "modified"
			}
			st.Files = append(st.Files, f)
		}
	}
	if st.Head, err = headCommit(ctx, repoPath); err != nil {
		return CommitState{}, err
	}
	inProgress, err := inProgressAt(ctx, repoPath)
	if err != nil {
		return CommitState{}, err
	}
	switch {
	case st.Branch == "(detached)":
		st.Block = CommitDetached
	case conflicts:
		st.Block = CommitConflict
	case inProgress:
		st.Block = CommitInProgress
	case partial:
		st.Block = CommitPartialStaging
	}
	return st, nil
}

// headCommit returns the commit HEAD names, or "" on a branch without
// commits yet.
func headCommit(ctx context.Context, repoPath string) (string, error) {
	res, err := Default.Run(ctx, Request{Dir: repoPath, Args: []string{"rev-parse", "--verify", "--quiet", "HEAD^{commit}"}})
	if err != nil {
		if res.ExitCode == 1 && ctx.Err() == nil {
			return "", nil
		}
		return "", failure(ctx, "rev-parse", err, res, res.Stderr)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// inProgressAt reports a merge, rebase, cherry-pick or bisect in progress,
// reading the clone's own Git directory (a linked worktree keeps its own).
func inProgressAt(ctx context.Context, repoPath string) (bool, error) {
	out, err := outputContext(ctx, repoPath, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return false, err
	}
	dir, ok := strings.CutSuffix(out, "\n")
	if !ok || !filepath.IsAbs(dir) {
		return false, newGitErrorContext(ctx, "rev-parse", errors.New("invalid Git directory"), nil)
	}
	inProgress, err := pullInProgress(ctx, dir)
	if err != nil {
		return false, newGitErrorContext(ctx, "status", err, nil)
	}
	return inProgress, nil
}

// CommitRequest is one save: the message, the paths the user selected (as
// CommitFile.Path names them), the HEAD the selection was made on and the
// identity the commit carries.
type CommitRequest struct {
	Message      string
	Paths        []string
	ExpectedHead string
	Identity     Identity
}

// CommitResult is a commit made, or the reason none was.
type CommitResult struct {
	Hash  string
	Block CommitBlock
}

var errInvalidMessage = errors.New("invalid commit message")

// CommitContext commits exactly the selected files with req.Message and
// req.Identity as both author and committer. It checks the working tree
// again right before git runs and refuses, with a CommitBlock, anything
// off the happy path. The message reaches git through stdin, unchanged;
// hooks run; nothing prompts. A commit that fails leaves the index as it
// found it.
func CommitContext(ctx context.Context, repoPath string, req CommitRequest) (CommitResult, error) {
	if strings.TrimSpace(req.Message) == "" {
		return CommitResult{Block: CommitEmptyMessage}, nil
	}
	if len(req.Message) > MaxCommitMessage || strings.ContainsRune(req.Message, 0) {
		return CommitResult{}, codedError("commit", CodeUnknown, errInvalidMessage)
	}
	if strings.TrimSpace(req.Identity.Name) == "" || strings.TrimSpace(req.Identity.Email) == "" {
		return CommitResult{}, codedError("commit", CodeUnknown, errors.New("commit identity is empty"))
	}
	if len(req.Paths) == 0 {
		return CommitResult{Block: CommitNothingSelected}, nil
	}
	st, err := ReadCommitState(ctx, repoPath)
	if err != nil {
		return CommitResult{}, err
	}
	if st.Block != "" {
		return CommitResult{Block: st.Block}, nil
	}
	if st.Head != req.ExpectedHead {
		return CommitResult{Block: CommitChangedSincePlan}, nil
	}
	pathspecs, untracked, ok := selection(st.Files, req.Paths)
	if !ok {
		return CommitResult{Block: CommitSelectionChanged}, nil
	}
	signing, err := ProbeCommitSigning(ctx, repoPath, req.Identity)
	if err != nil {
		return CommitResult{}, err
	}
	if signing == SigningNeedsInput {
		return CommitResult{Block: CommitSigning}, nil
	}

	list, err := os.CreateTemp("", "gitbox-commit-*")
	if err != nil {
		return CommitResult{}, codedError("commit", CodeUnknown, err)
	}
	defer func() { _ = os.Remove(list.Name()) }()
	_, err = list.Write(nulList(pathspecs))
	if closeErr := list.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return CommitResult{}, codedError("commit", CodeUnknown, err)
	}

	// A new file has to be in the index before commit --only can take it.
	if len(untracked) > 0 {
		res, err := Default.Run(ctx, Request{Dir: repoPath, Args: []string{"--literal-pathspecs", "add", "--pathspec-from-file=-", "--pathspec-file-nul"},
			Stdin: bytes.NewReader(nulList(untracked)), NoTTY: true})
		if err != nil {
			fail := failure(ctx, "add", err, res, res.combined())
			unstage(repoPath, untracked)
			return CommitResult{}, fail
		}
	}

	message := req.Message
	if !strings.HasSuffix(message, "\n") {
		message += "\n"
	}
	args := []string{"--literal-pathspecs", "commit", "--only", "--quiet", "--cleanup=verbatim", "-F", "-",
		"--pathspec-from-file=" + list.Name(), "--pathspec-file-nul"}
	res, err := Default.Run(ctx, Request{Dir: repoPath, Args: args, Stdin: strings.NewReader(message), NoTTY: true,
		extraEnv: commitEnv(req.Identity)})
	if err != nil {
		fail := failure(ctx, "commit", err, res, res.combined())
		fail.Code = commitFailureCode(ctx, repoPath, fail)
		fail.Hint = "error.git." + string(fail.Code)
		unstage(repoPath, untracked)
		return CommitResult{}, fail
	}
	hash, err := headCommit(ctx, repoPath)
	if err != nil {
		return CommitResult{}, err
	}
	return CommitResult{Hash: hash}, nil
}

// commitEnv makes req's identity the author and committer of the commit,
// over every config key and inherited variable, and keeps an editor and an
// ssh askpass from asking for anything.
func commitEnv(id Identity) []string {
	return []string{
		"GIT_AUTHOR_NAME=" + id.Name, "GIT_AUTHOR_EMAIL=" + id.Email,
		"GIT_COMMITTER_NAME=" + id.Name, "GIT_COMMITTER_EMAIL=" + id.Email,
		"GIT_EDITOR=:", "SSH_ASKPASS_REQUIRE=never",
	}
}

// selection maps the selected paths to the pathspecs of the commit (both
// sides of a rename) and the untracked files to add first. Every selected
// path must still be a change; ok is false when one is not.
func selection(files []CommitFile, paths []string) (pathspecs, untracked []string, ok bool) {
	byPath := make(map[string]CommitFile, len(files))
	for _, f := range files {
		byPath[f.Path] = f
	}
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		f, found := byPath[p]
		if !found {
			return nil, nil, false
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		pathspecs = append(pathspecs, f.Path)
		if f.OrigPath != "" {
			pathspecs = append(pathspecs, f.OrigPath)
		}
		if f.Untracked {
			untracked = append(untracked, f.Path)
		}
	}
	return pathspecs, untracked, true
}

func nulList(paths []string) []byte {
	var b bytes.Buffer
	for _, p := range paths {
		b.WriteString(p)
		b.WriteByte(0)
	}
	return b.Bytes()
}

// unstage takes back out of the index the new files a failed commit added,
// so the clone is as the user left it. It runs on its own context: the
// commit's may have been cancelled.
func unstage(repoPath string, untracked []string) {
	if len(untracked) == 0 {
		return
	}
	_, _ = Default.Run(context.Background(), Request{Dir: repoPath,
		Args:  []string{"--literal-pathspecs", "rm", "--cached", "--quiet", "--ignore-unmatch", "--pathspec-from-file=-", "--pathspec-file-nul"},
		Stdin: bytes.NewReader(nulList(untracked))})
}

// commitHooks are the hooks that can stop a commit made with -F.
var commitHooks = []string{"pre-commit", "prepare-commit-msg", "commit-msg"}

// commitFailureCode refines the code of a failed commit: a signature git
// could not make, or a hook that said no. The hook's output stays in the
// error's private text.
func commitFailureCode(ctx context.Context, repoPath string, e *GitError) GitCode {
	if e.Code != CodeUnknown {
		return e.Code
	}
	text := strings.ToLower(e.stderr)
	for _, fragment := range []string{"failed to sign", "gpg failed", "signing failed", "couldn't sign", "could not sign"} {
		if strings.Contains(text, fragment) {
			return CodeSigningFailed
		}
	}
	if slices.ContainsFunc(commitHooks, func(name string) bool { return hookPresent(ctx, repoPath, name) }) {
		return CodeHookRejected
	}
	return CodeUnknown
}

// hookPresent reports whether the clone has the named hook, where git looks
// for it (core.hooksPath included).
func hookPresent(ctx context.Context, repoPath, name string) bool {
	out, err := outputContext(context.WithoutCancel(ctx), repoPath, "rev-parse", "--git-path", "hooks/"+name)
	if err != nil {
		return false
	}
	path := strings.TrimSpace(out)
	if !filepath.IsAbs(path) {
		path = filepath.Join(repoPath, path)
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
