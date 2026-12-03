package git

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// The History graph's reader (#548). It reads one page of a clone's history
// with its branches and HEAD, and lays it out. Every command runs with
// localObjectsOnly and --no-optional-locks: reading the graph never fetches
// a promised object of a partial clone and never writes to the clone.

const (
	// GraphPageSize is how many commits one page adds.
	GraphPageSize = 200
	// GraphMaxCommits bounds the history the window can load. Older history
	// stays in the terminal.
	GraphMaxCommits = 10000
	// graphMarkLimit bounds how many unpublished or incoming commits get
	// their mark.
	graphMarkLimit = 2000
)

// GraphRef is a branch label on a commit.
type GraphRef struct {
	// Name is the short name: "main" or "origin/main".
	Name string `json:"name"`
	// Remote marks a remote-tracking branch.
	Remote bool `json:"remote,omitempty"`
	// Current marks the branch HEAD is on.
	Current bool `json:"current,omitempty"`
	// Upstream marks the current branch's upstream.
	Upstream bool `json:"upstream,omitempty"`
	// Default marks the default branch and its copy on origin.
	Default bool `json:"default,omitempty"`
}

// GraphRow is one row of the graph: a commit, or the unsaved changes above
// the commit HEAD names.
// The layout's fields are copied, not embedded: the window's binding
// generator skips embedded structs.
type GraphRow struct {
	Col     int         `json:"col"`
	In      []GraphEdge `json:"in"`
	Through []GraphEdge `json:"through"`
	Out     []GraphEdge `json:"out"`
	Main    bool        `json:"main,omitempty"`
	// Hash is empty on the unsaved changes row.
	Hash    string     `json:"hash"`
	Parents []string   `json:"parents"`
	Subject string     `json:"subject"`
	Author  string     `json:"author"`
	Time    int64      `json:"time"`
	Refs    []GraphRef `json:"refs,omitempty"`
	// Head marks the commit HEAD names ("You are here").
	Head bool `json:"head,omitempty"`
	// Unsaved marks the unsaved changes row.
	Unsaved bool `json:"unsaved,omitempty"`
	// Unpublished marks a commit of the current branch its upstream lacks.
	Unpublished bool `json:"unpublished,omitempty"`
	// Incoming marks an upstream commit the current branch lacks.
	Incoming bool `json:"incoming,omitempty"`
}

// GraphPage is one page of rows.
type GraphPage struct {
	Rows []GraphRow `json:"rows"`
	// More reports older history past this page.
	More bool `json:"more"`
	// Capped reports that More stops at GraphMaxCommits.
	Capped bool `json:"capped,omitempty"`
	// Branch is the current branch; empty on a detached HEAD.
	Branch   string `json:"branch,omitempty"`
	Detached bool   `json:"detached,omitempty"`
	// Upstream is the current branch's upstream, as "origin/main".
	Upstream string `json:"upstream,omitempty"`
}

// graphCommit is one commit as git log prints it.
type graphCommit struct {
	hash, subject, author string
	parents               []string
	time                  int64
}

type graphRefs struct {
	byHash   map[string][]GraphRef
	head     string // the commit HEAD names; empty in a clone with no commit
	branch   string // the current branch's short name
	upstream string // its upstream's short name
	mainTip  string // the default branch's tip
}

// ReadGraph reads the rows past the first skip commits: one page, plus the
// unsaved changes row on the first page when unsaved is set.
func ReadGraph(ctx context.Context, repoPath string, skip int, unsaved bool) (GraphPage, error) {
	if skip < 0 || skip > GraphMaxCommits {
		return GraphPage{}, errors.New("invalid history position")
	}
	refs, err := readGraphRefs(ctx, repoPath)
	if err != nil {
		return GraphPage{}, err
	}
	page := GraphPage{Rows: []GraphRow{}, Branch: refs.branch, Detached: refs.head != "" && refs.branch == "", Upstream: refs.upstream}
	if refs.head == "" && len(refs.byHash) == 0 {
		return page, nil // a clone with no commit yet
	}
	want := min(skip+GraphPageSize, GraphMaxCommits)
	commits, err := readGraphCommits(ctx, repoPath, refs.head != "", want+1)
	if err != nil {
		return GraphPage{}, err
	}
	page.More = len(commits) > want
	page.Capped = want == GraphMaxCommits && page.More
	if page.Capped {
		page.More = false
	}
	commits = commits[:min(len(commits), want)]

	ahead, behind := map[string]bool{}, map[string]bool{}
	if refs.branch != "" && refs.upstream != "" {
		ahead, behind, err = readGraphMarks(ctx, repoPath)
		if err != nil {
			return GraphPage{}, err
		}
	}

	input := make([]LayoutCommit, 0, len(commits)+1)
	worktree := unsaved && refs.head != ""
	if worktree {
		input = append(input, LayoutCommit{Parents: []string{refs.head}})
	}
	for _, c := range commits {
		input = append(input, LayoutCommit{Hash: c.hash, Parents: c.parents})
	}
	layout := LayoutGraph(input, refs.mainTip)

	if worktree {
		if skip == 0 {
			page.Rows = append(page.Rows, withLayout(GraphRow{Parents: []string{refs.head}, Unsaved: true}, layout[0]))
		}
		layout = layout[1:]
	}
	for i := skip; i < len(commits); i++ {
		c := commits[i]
		page.Rows = append(page.Rows, withLayout(GraphRow{
			Hash:        c.hash,
			Parents:     c.parents,
			Subject:     c.subject,
			Author:      c.author,
			Time:        c.time,
			Refs:        refs.byHash[c.hash],
			Head:        c.hash == refs.head,
			Unpublished: ahead[c.hash],
			Incoming:    behind[c.hash],
		}, layout[i]))
	}
	return page, nil
}

// withLayout copies a row's layout into it.
func withLayout(row GraphRow, l LayoutRow) GraphRow {
	row.Col, row.In, row.Through, row.Out, row.Main = l.Col, l.In, l.Through, l.Out, l.Main
	return row
}

// Layout returns the row's layout.
func (r GraphRow) Layout() LayoutRow {
	return LayoutRow{Col: r.Col, In: r.In, Through: r.Through, Out: r.Out, Main: r.Main}
}

// readGraphRefs reads the branches, HEAD, the current branch's upstream and
// the default branch's tip.
func readGraphRefs(ctx context.Context, repoPath string) (graphRefs, error) {
	out, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "for-each-ref",
		"--format=%(objectname)%00%(refname)%00%(HEAD)%00%(upstream)", "refs/heads", "refs/remotes")
	if err != nil {
		return graphRefs{}, err
	}
	refs := graphRefs{byHash: map[string][]GraphRef{}}
	tips := map[string]string{}
	var upstreamRef string
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) != 4 {
			return graphRefs{}, errors.New("invalid branch record")
		}
		hash, full := f[0], f[1]
		tips[full] = hash
		var ref GraphRef
		switch {
		case strings.HasPrefix(full, "refs/heads/"):
			ref.Name = strings.TrimPrefix(full, "refs/heads/")
		case strings.HasPrefix(full, "refs/remotes/"):
			ref.Name, ref.Remote = strings.TrimPrefix(full, "refs/remotes/"), true
			if strings.HasSuffix(ref.Name, "/HEAD") {
				continue // origin/HEAD names the default branch, not a branch
			}
		default:
			continue
		}
		if f[2] == "*" {
			ref.Current = true
			refs.branch = ref.Name
			upstreamRef = f[3]
		}
		refs.byHash[hash] = append(refs.byHash[hash], ref)
	}
	// A gone upstream (its branch deleted on the server) has nothing to mark.
	if strings.HasPrefix(upstreamRef, "refs/remotes/") && tips[upstreamRef] != "" {
		refs.upstream = strings.TrimPrefix(upstreamRef, "refs/remotes/")
		for hash, list := range refs.byHash {
			for i := range list {
				if list[i].Remote && list[i].Name == refs.upstream {
					refs.byHash[hash][i].Upstream = true
				}
			}
		}
	}

	head, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil && exitCode(err) != 1 {
		return graphRefs{}, err
	}
	refs.head = strings.TrimSpace(head)

	if name, err := DefaultBranchContext(ctx, repoPath); err == nil {
		refs.mainTip = tips["refs/heads/"+name]
		if refs.mainTip == "" {
			refs.mainTip = tips["refs/remotes/origin/"+name]
		}
		for hash, list := range refs.byHash {
			for i, r := range list {
				if r.Name == name && !r.Remote || r.Name == "origin/"+name && r.Remote {
					refs.byHash[hash][i].Default = true
				}
			}
		}
	}
	return refs, nil
}

// readGraphCommits reads up to limit commits of every branch and HEAD, in
// topological order.
func readGraphCommits(ctx context.Context, repoPath string, withHead bool, limit int) ([]graphCommit, error) {
	args := []string{"--no-optional-locks", "log", "--no-color", "--no-decorate", "--no-show-signature",
		"--encoding=UTF-8", "--topo-order", "-z", "--max-count=" + strconv.Itoa(limit),
		"--format=%H%x00%P%x00%an%x00%at%x00%s", "--branches", "--remotes"}
	if withHead {
		args = append(args, "HEAD")
	}
	out, err := localObjectOutput(ctx, repoPath, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	return parseGraphCommits(out)
}

func parseGraphCommits(out string) ([]graphCommit, error) {
	commits := []graphCommit{}
	if out == "" {
		return commits, nil
	}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	if len(fields)%5 != 0 {
		return nil, errors.New("invalid commit record")
	}
	for i := 0; i < len(fields); i += 5 {
		t, err := strconv.ParseInt(fields[i+3], 10, 64)
		if err != nil || len(fields[i]) < 40 {
			return nil, errors.New("invalid commit record")
		}
		commits = append(commits, graphCommit{
			hash:    fields[i],
			parents: strings.Fields(fields[i+1]),
			author:  fields[i+2],
			time:    t,
			subject: fields[i+4],
		})
	}
	return commits, nil
}

// readGraphMarks reads the current branch's unpublished and incoming commits.
func readGraphMarks(ctx context.Context, repoPath string) (ahead, behind map[string]bool, err error) {
	out, err := localObjectOutput(ctx, repoPath, "--no-optional-locks", "rev-list", "--left-right",
		"--max-count="+strconv.Itoa(graphMarkLimit), "HEAD...@{upstream}", "--")
	if err != nil {
		return nil, nil, err
	}
	ahead, behind = map[string]bool{}, map[string]bool{}
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "<"):
			ahead[line[1:]] = true
		case strings.HasPrefix(line, ">"):
			behind[line[1:]] = true
		}
	}
	return ahead, behind, nil
}
