package git

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// The History's version detail (#574) reads one commit: its message, who
// made and saved it, where it lives, what it changed and where it comes
// from. Like the graph reader, every command runs with localObjectsOnly and
// --no-optional-locks: reading a version never fetches a promised object of
// a partial clone and never writes to the clone. The changed files are the
// one block a partial clone may lack; they come back unavailable and the
// rest of the detail still reads.

// maxCommitFiles bounds how many changed files one detail lists. Files
// counts them all.
const maxCommitFiles = 500

// CommitPerson is the author or the committer of a commit.
type CommitPerson struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Time  int64  `json:"time"`
}

// CommitParent is a commit a version comes from.
type CommitParent struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	// Branch names the line the parent belongs to, for a merge's parents,
	// when a branch still reaches it; empty otherwise.
	Branch string `json:"branch,omitempty"`
}

// VersionFile is one file a commit changed.
type VersionFile struct {
	Path string `json:"path"`
	// OldPath is the file's earlier path, for a rename or a copy.
	OldPath string `json:"oldPath,omitempty"`
	// Kind is git's status letter: A, M, D, R, C or T.
	Kind    string `json:"kind"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Binary  bool   `json:"binary,omitempty"`
}

// CommitRef is a branch or tag that contains a commit.
type CommitRef struct {
	Name   string `json:"name"`
	Remote bool   `json:"remote,omitempty"`
	Tag    bool   `json:"tag,omitempty"`
}

// CommitDetail is one version, as the detail panel shows it.
type CommitDetail struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	// Body is the message after its subject paragraph.
	Body      string         `json:"body,omitempty"`
	Author    CommitPerson   `json:"author"`
	Committer CommitPerson   `json:"committer"`
	Parents   []CommitParent `json:"parents"`
	// Signed reports a signature in the commit. It is not verified: that
	// needs keys and time the detail does not spend.
	Signed bool `json:"signed,omitempty"`
	// Refs are the branches and tags that contain the commit.
	Refs []CommitRef `json:"refs"`
	// OnHead reports that HEAD contains the commit; Distance then counts
	// the commits between them (0 is HEAD itself).
	OnHead   bool `json:"onHead,omitempty"`
	Distance int  `json:"distance"`
	// Local reports that HEAD or a local branch contains the commit;
	// Remote, that a remote-tracking branch does.
	Local  bool `json:"local,omitempty"`
	Remote bool `json:"remote,omitempty"`
	// Files lists up to maxCommitFiles changed files, against the first
	// parent; Total counts them all. FilesUnavailable reports that this
	// clone lacks what the list needs, as a partial clone may.
	Files      []VersionFile `json:"files"`
	FilesTotal int           `json:"filesTotal"`
	// Added and Removed count the lines of every changed file, listed or
	// not.
	Added            int  `json:"added"`
	Removed          int  `json:"removed"`
	FilesUnavailable bool `json:"filesUnavailable,omitempty"`
}

// fullHash matches a full SHA-1 or SHA-256 object name. The window passes
// a row's hash, never a name a user typed.
var fullHash = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// ReadCommitDetail reads one commit's detail.
func ReadCommitDetail(ctx context.Context, repoPath, hash string) (CommitDetail, error) {
	if !fullHash.MatchString(hash) {
		return CommitDetail{}, errors.New("invalid version")
	}
	d, err := readCommitMeta(ctx, repoPath, hash)
	if err != nil {
		return CommitDetail{}, err
	}
	if d.Signed, err = readCommitSigned(ctx, repoPath, hash); err != nil {
		return CommitDetail{}, err
	}
	if err := readCommitParents(ctx, repoPath, &d); err != nil {
		return CommitDetail{}, err
	}
	if err := readCommitPlace(ctx, repoPath, &d); err != nil {
		return CommitDetail{}, err
	}
	files, err := readCommitFiles(ctx, repoPath, hash, d.Parents)
	if err != nil {
		if ctx.Err() != nil {
			return CommitDetail{}, err
		}
		d.FilesUnavailable = true
		files = []VersionFile{}
	}
	for _, f := range files {
		d.Added += f.Added
		d.Removed += f.Removed
	}
	d.FilesTotal = len(files)
	d.Files = files[:min(len(files), maxCommitFiles)]
	return d, nil
}

func readCommitMeta(ctx context.Context, repoPath, hash string) (CommitDetail, error) {
	out, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "log", "-1", "--no-color", "--no-decorate",
		"--no-show-signature", "--encoding=UTF-8", "-z",
		"--format=%H%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%B", hash, "--")
	if err != nil {
		return CommitDetail{}, err
	}
	f := strings.SplitN(strings.TrimSuffix(out, "\x00"), "\x00", 10)
	if len(f) != 10 || f[0] != hash {
		return CommitDetail{}, errors.New("invalid commit record")
	}
	at, err1 := strconv.ParseInt(f[4], 10, 64)
	ct, err2 := strconv.ParseInt(f[7], 10, 64)
	if err1 != nil || err2 != nil {
		return CommitDetail{}, errors.New("invalid commit record")
	}
	d := CommitDetail{
		Hash:      hash,
		Subject:   f[8],
		Body:      messageBody(f[9]),
		Author:    CommitPerson{Name: f[2], Email: f[3], Time: at},
		Committer: CommitPerson{Name: f[5], Email: f[6], Time: ct},
		Parents:   []CommitParent{},
	}
	for _, p := range strings.Fields(f[1]) {
		d.Parents = append(d.Parents, CommitParent{Hash: p})
	}
	return d, nil
}

// messageBody drops a message's subject paragraph and its surrounding
// blank lines.
func messageBody(message string) string {
	message = strings.TrimSpace(strings.ReplaceAll(message, "\r\n", "\n"))
	_, body, found := strings.Cut(message, "\n\n")
	if !found {
		return ""
	}
	return strings.TrimSpace(body)
}

// readCommitSigned looks for a signature header in the raw commit, without
// verifying it.
func readCommitSigned(ctx context.Context, repoPath, hash string) (bool, error) {
	out, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "cat-file", "commit", hash)
	if err != nil {
		return false, err
	}
	header, _, _ := strings.Cut(out, "\n\n")
	for line := range strings.SplitSeq(header, "\n") {
		if strings.HasPrefix(line, "gpgsig ") || strings.HasPrefix(line, "gpgsig-sha256 ") {
			return true, nil
		}
	}
	return false, nil
}

// readCommitParents adds each parent's subject and, for a merge, the line
// each parent belongs to.
func readCommitParents(ctx context.Context, repoPath string, d *CommitDetail) error {
	if len(d.Parents) == 0 {
		return nil
	}
	hashes := make([]string, len(d.Parents))
	for i, p := range d.Parents {
		hashes[i] = p.Hash
	}
	args := append([]string{"--no-optional-locks", "log", "--no-walk=unsorted", "--no-color", "--no-decorate",
		"--no-show-signature", "--encoding=UTF-8", "-z", "--format=%H%x00%s"}, hashes...)
	out, err := localObjectOutput(ctx, repoPath, append(args, "--")...)
	if err != nil {
		return err
	}
	subjects := map[string]string{}
	f := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for i := 0; i+1 < len(f); i += 2 {
		subjects[f[i]] = f[i+1]
	}
	for i := range d.Parents {
		d.Parents[i].Subject = subjects[d.Parents[i].Hash]
	}
	if len(d.Parents) < 2 {
		return nil
	}
	args = append([]string{"--no-optional-locks", "name-rev", "--name-only",
		"--refs=refs/heads/*", "--refs=refs/remotes/*", "--exclude=refs/remotes/*/HEAD"}, hashes...)
	out, err = localObjectOutput(ctx, repoPath, args...)
	if err != nil {
		return err
	}
	names := strings.Split(strings.TrimSpace(out), "\n")
	for i := range d.Parents {
		if i < len(names) {
			d.Parents[i].Branch = lineName(names[i])
		}
	}
	return nil
}

// lineName turns a name-rev answer into the branch whose own line holds the
// commit: "topic~2" is topic, while "main~1^2" sits on a side line no branch
// names any more, and "undefined" has no branch at all.
func lineName(rev string) string {
	rev = strings.TrimSpace(rev)
	if rev == "" || rev == "undefined" || strings.Contains(rev, "^") {
		return ""
	}
	name, _, _ := strings.Cut(rev, "~")
	return strings.TrimPrefix(strings.TrimPrefix(name, "remotes/"), "heads/")
}

// readCommitPlace reads the branches and tags that contain the commit and
// how it stands to HEAD.
func readCommitPlace(ctx context.Context, repoPath string, d *CommitDetail) error {
	out, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "for-each-ref", "--contains", d.Hash,
		"--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return err
	}
	d.Refs = []CommitRef{}
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "refs/heads/"):
			d.Refs = append(d.Refs, CommitRef{Name: strings.TrimPrefix(line, "refs/heads/")})
			d.Local = true
		case strings.HasPrefix(line, "refs/remotes/"):
			name := strings.TrimPrefix(line, "refs/remotes/")
			if strings.HasSuffix(name, "/HEAD") {
				continue
			}
			d.Refs = append(d.Refs, CommitRef{Name: name, Remote: true})
			d.Remote = true
		case strings.HasPrefix(line, "refs/tags/"):
			d.Refs = append(d.Refs, CommitRef{Name: strings.TrimPrefix(line, "refs/tags/"), Tag: true})
		}
	}

	d.Distance = -1
	head, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil && exitCode(err) != 1 {
		return err
	}
	if strings.TrimSpace(head) == "" {
		return nil
	}
	if _, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "merge-base", "--is-ancestor", d.Hash, "HEAD"); err != nil {
		if exitCode(err) == 1 {
			return nil
		}
		return err
	}
	count, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "rev-list", "--count", d.Hash+"..HEAD", "--")
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(strings.TrimSpace(count))
	if err != nil {
		return errors.New("invalid commit count")
	}
	d.OnHead, d.Local, d.Distance = true, true, n
	return nil
}

// readCommitFiles lists the files a commit changed against its first
// parent, or against nothing for a root commit, with renames detected.
func readCommitFiles(ctx context.Context, repoPath, hash string, parents []CommitParent) ([]VersionFile, error) {
	base := []string{"--no-optional-locks", "diff-tree", "-r", "-M", "-z", "--no-commit-id", "--no-ext-diff", "--no-textconv"}
	var target []string
	if len(parents) == 0 {
		target = []string{"--root", hash}
	} else {
		target = []string{parents[0].Hash, hash}
	}
	status, err := localObjectOutput(ctx, repoPath, append(append(append([]string{}, base...), "--name-status"), append(target, "--")...)...)
	if err != nil {
		return nil, err
	}
	numstat, err := localObjectOutput(ctx, repoPath, append(append(append([]string{}, base...), "--numstat"), append(target, "--")...)...)
	if err != nil {
		return nil, err
	}
	return parseCommitFiles(status, numstat)
}

// parseCommitFiles pairs diff-tree's -z name-status and numstat records,
// which list the same files in the same order.
func parseCommitFiles(status, numstat string) ([]VersionFile, error) {
	files := []VersionFile{}
	s := strings.Split(strings.TrimSuffix(status, "\x00"), "\x00")
	for i := 0; i < len(s) && s[i] != ""; {
		f := VersionFile{Kind: s[i][:1]}
		switch f.Kind {
		case "R", "C":
			if i+2 >= len(s) {
				return nil, errors.New("invalid file record")
			}
			f.OldPath, f.Path = s[i+1], s[i+2]
			i += 3
		default:
			if i+1 >= len(s) {
				return nil, errors.New("invalid file record")
			}
			f.Path = s[i+1]
			i += 2
		}
		files = append(files, f)
	}

	n := strings.Split(strings.TrimSuffix(numstat, "\x00"), "\x00")
	k := 0
	for i := 0; i < len(n) && n[i] != "" && k < len(files); k++ {
		fields := strings.SplitN(n[i], "\t", 3)
		if len(fields) != 3 {
			return nil, errors.New("invalid file record")
		}
		if fields[0] == "-" && fields[1] == "-" {
			files[k].Binary = true
		} else {
			a, err1 := strconv.Atoi(fields[0])
			r, err2 := strconv.Atoi(fields[1])
			if err1 != nil || err2 != nil {
				return nil, errors.New("invalid file record")
			}
			files[k].Added, files[k].Removed = a, r
		}
		// A rename's numstat record leaves its path empty and adds the old
		// and new paths as two more fields.
		if fields[2] == "" {
			i += 3
		} else {
			i++
		}
	}
	if k != len(files) {
		return nil, errors.New("invalid file record")
	}
	return files, nil
}
