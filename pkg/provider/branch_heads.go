package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// BranchQuery asks for the default branch of one repository and the heads
// of a few named branches.
type BranchQuery struct {
	// Repo is the repository's full path: "owner/name" on GitHub, the
	// project's full path ("group/subgroup/name") on GitLab.
	Repo string
	// Branches are branch names without refs/heads/. The default branch is
	// always reported and need not be listed.
	Branches []string
}

// BranchHeads is the answer for one BranchQuery.
type BranchHeads struct {
	// DefaultBranch is the repository's default branch; empty for an
	// empty repository.
	DefaultBranch string
	// Heads maps the default branch and each requested branch that exists
	// to its head commit. A branch the repository lacks is absent.
	Heads map[string]string
	// Err is why the repository has no answer: a *ProviderError whose
	// class says whether it is missing or invisible to the token, or why
	// its whole request failed. Nil when the repository answered.
	Err error
}

// BranchHeadsProvider reports branch heads of many repositories in a few
// requests. Implemented by GitHub and GitLab through GraphQL.
type BranchHeadsProvider interface {
	// BranchHeads answers every query, in order, with one request per
	// batch of up to the provider's batch size (GitHubBranchBatch,
	// GitLabBranchBatch). After a rate limit, a rejected credential or a
	// request that timed out it sends no further request and gives the
	// remaining queries that error. WithRequestTimeout bounds each request.
	BranchHeads(ctx context.Context, baseURL, token, username string, queries []BranchQuery) []BranchHeads
}

const (
	// GitHubBranchBatch is how many repositories one GitHub request asks
	// for. GitHub documents no alias limit for queries without
	// connections; this keeps a request well inside its 10-second limit.
	GitHubBranchBatch = 50
	// GitLabBranchBatch is how many projects one GitLab request asks for,
	// inside GitLab's query complexity limit of 250 and its 10,000
	// character query limit.
	GitLabBranchBatch = 20
)

// graphQLResponse is the envelope of every GraphQL answer. The error
// messages are untrusted text and are never read.
type graphQLResponse struct {
	Data   map[string]json.RawMessage `json:"data"`
	Errors []graphQLIssue             `json:"errors"`
}

type graphQLIssue struct {
	Type       string `json:"type"` // GitHub: NOT_FOUND, FORBIDDEN, RATE_LIMITED, …
	Path       []any  `json:"path"`
	Extensions struct {
		Code string `json:"code"`
	} `json:"extensions"`
}

// alias reports the top-level field this issue belongs to, if any.
func (i graphQLIssue) alias() string {
	if len(i.Path) == 0 {
		return ""
	}
	s, _ := i.Path[0].(string)
	return s
}

func (i graphQLIssue) kind() string {
	if i.Type != "" {
		return strings.ToUpper(i.Type)
	}
	return strings.ToUpper(i.Extensions.Code)
}

// graphQLBatch describes how one provider asks for and reads branch heads.
type graphQLBatch struct {
	endpoint string
	headers  map[string]string
	size     int
	// valid rejects a repository path the provider cannot name.
	valid func(repo string) bool
	// field returns the GraphQL text for repository i of the request and
	// adds its variables.
	field func(i int, q BranchQuery, branches []string, vars map[string]any, decls *[]string) string
	// decode reads one repository's answer; ok is false when the
	// repository is null.
	decode func(raw json.RawMessage, branches []string) (BranchHeads, bool)
}

// requestTimeoutKey carries WithRequestTimeout's bound.
type requestTimeoutKey struct{}

// WithRequestTimeout bounds each request of a batched call, one chunk of
// BranchHeads, to d, within the provider's own bound for a request. The
// whole call then takes at most d per chunk.
func WithRequestTimeout(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, requestTimeoutKey{}, d)
}

// branchHeads sends queries in batches and assembles the answers.
func (b graphQLBatch) branchHeads(ctx context.Context, queries []BranchQuery) []BranchHeads {
	out := make([]BranchHeads, len(queries))
	var stop error
	for start := 0; start < len(queries); start += b.size {
		end := min(start+b.size, len(queries))
		if stop == nil {
			stop = b.request(ctx, queries[start:end], out[start:end])
		}
		if stop != nil {
			for i := start; i < end; i++ {
				if out[i].Err == nil && out[i].Heads == nil {
					out[i].Err = stop
				}
			}
		}
	}
	return out
}

// request sends one batch. It returns the error that must stop the
// remaining batches: a rate limit or a rejected credential.
func (b graphQLBatch) request(ctx context.Context, queries []BranchQuery, out []BranchHeads) error {
	vars := map[string]any{}
	var decls, fields []string
	wanted := make([][]string, len(queries))
	for i, q := range queries {
		if !b.valid(q.Repo) {
			out[i].Err = repoError(b.endpoint, ClassNotFound)
			continue
		}
		wanted[i] = uniqueBranches(q.Branches)
		fields = append(fields, b.field(i, q, wanted[i], vars, &decls))
	}
	if len(fields) == 0 {
		return nil
	}
	query := "query"
	if len(decls) > 0 {
		query += "(" + strings.Join(decls, ",") + ")"
	}
	query += "{" + strings.Join(fields, " ") + "}"
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return b.fail(out, requestError(http.MethodPost, b.endpoint))
	}

	if d, ok := ctx.Value(requestTimeoutKey{}).(time.Duration); ok && d > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d)
		defer cancel()
	}
	var resp graphQLResponse
	headers, err := doPost(ctx, b.endpoint, b.headers, bytes.NewReader(body), &resp)
	if err != nil {
		// A server that let one request time out would let the next one
		// too: the batch stops, so it costs one bound, not one per chunk.
		if class := ErrorClass(err); class == ClassRateLimited || class == ClassUnauthorized || class == ClassTimeout {
			return b.fail(out, err)
		}
		_ = b.fail(out, err)
		return nil
	}
	return b.read(resp, headers, wanted, out)
}

// read turns one GraphQL answer into per-repository results.
func (b graphQLBatch) read(resp graphQLResponse, headers http.Header, wanted [][]string, out []BranchHeads) error {
	issues := map[string]string{}
	for _, issue := range resp.Errors {
		if issue.kind() == "RATE_LIMITED" {
			return b.fail(out, graphQLError(b.endpoint, ClassRateLimited, headers))
		}
		if alias := issue.alias(); alias != "" {
			issues[alias] = issue.kind()
		}
	}
	if len(resp.Data) == 0 {
		class := ClassUnknown
		if headers.Get("X-RateLimit-Remaining") == "0" {
			class = ClassRateLimited
		}
		err := graphQLError(b.endpoint, class, headers)
		if class == ClassRateLimited {
			return b.fail(out, err)
		}
		_ = b.fail(out, err)
		return nil
	}
	for i := range out {
		if out[i].Err != nil {
			continue
		}
		alias := fmt.Sprintf("r%d", i)
		heads, ok := b.decode(resp.Data[alias], wanted[i])
		if ok {
			out[i] = heads
			continue
		}
		class := ClassNotFound
		switch issues[alias] {
		case "", "NOT_FOUND":
		case "FORBIDDEN":
			class = ClassForbidden
		default:
			class = ClassUnknown
		}
		out[i].Err = repoError(b.endpoint, class)
	}
	return nil
}

// fail gives every unanswered repository of the batch err, and returns it.
func (b graphQLBatch) fail(out []BranchHeads, err error) error {
	for i := range out {
		if out[i].Err == nil {
			out[i] = BranchHeads{Err: err}
		}
	}
	return err
}

func uniqueBranches(branches []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, b := range branches {
		if b != "" && !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	return out
}

// objectID reports a full SHA-1 or SHA-256 commit name; anything else a
// server returns is not taken for a head.
func objectID(s string) bool {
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

// decodeFields reads a JSON object into its members, or reports a null.
func decodeFields(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil, false
	}
	return fields, true
}

// --- GitHub ---

func (g *GitHub) graphQLEndpoint(baseURL string) string {
	api := g.apiBase(baseURL)
	if enterprise, ok := strings.CutSuffix(api, "/api/v3"); ok {
		return enterprise + "/api/graphql"
	}
	return api + "/graphql"
}

// BranchHeads implements BranchHeadsProvider with GitHub's GraphQL API.
func (g *GitHub) BranchHeads(ctx context.Context, baseURL, token, _ string, queries []BranchQuery) []BranchHeads {
	return graphQLBatch{
		endpoint: g.graphQLEndpoint(baseURL),
		headers:  g.authHeaders(token),
		size:     GitHubBranchBatch,
		valid: func(repo string) bool {
			owner, name, ok := strings.Cut(repo, "/")
			return ok && owner != "" && name != "" && !strings.Contains(name, "/")
		},
		field: func(i int, q BranchQuery, branches []string, vars map[string]any, decls *[]string) string {
			owner, name, _ := strings.Cut(q.Repo, "/")
			vars[fmt.Sprintf("o%d", i)], vars[fmt.Sprintf("n%d", i)] = owner, name
			*decls = append(*decls, fmt.Sprintf("$o%d:String!", i), fmt.Sprintf("$n%d:String!", i))
			var refs strings.Builder
			for j, branch := range branches {
				v := fmt.Sprintf("q%d_%d", i, j)
				vars[v] = "refs/heads/" + branch
				*decls = append(*decls, "$"+v+":String!")
				fmt.Fprintf(&refs, " b%d:ref(qualifiedName:$%s){target{oid}}", j, v)
			}
			return fmt.Sprintf("r%d:repository(owner:$o%d,name:$n%d){defaultBranchRef{name target{oid}}%s}", i, i, i, refs.String())
		},
		decode: decodeGitHubRepo,
	}.branchHeads(ctx, queries)
}

func decodeGitHubRepo(raw json.RawMessage, branches []string) (BranchHeads, bool) {
	fields, ok := decodeFields(raw)
	if !ok {
		return BranchHeads{}, false
	}
	type ref struct {
		Name   string `json:"name"`
		Target *struct {
			Oid string `json:"oid"`
		} `json:"target"`
	}
	heads := BranchHeads{Heads: map[string]string{}}
	var def *ref
	if json.Unmarshal(fields["defaultBranchRef"], &def) == nil && def != nil && def.Name != "" &&
		def.Target != nil && objectID(def.Target.Oid) {
		heads.DefaultBranch = def.Name
		heads.Heads[def.Name] = def.Target.Oid
	}
	for j, branch := range branches {
		var r *ref
		if json.Unmarshal(fields[fmt.Sprintf("b%d", j)], &r) == nil && r != nil && r.Target != nil && objectID(r.Target.Oid) {
			heads.Heads[branch] = r.Target.Oid
		}
	}
	return heads, true
}

// --- GitLab ---

// BranchHeads implements BranchHeadsProvider with GitLab's GraphQL API.
// The default branch comes from the repository's HEAD.
func (g *GitLab) BranchHeads(ctx context.Context, baseURL, token, _ string, queries []BranchQuery) []BranchHeads {
	return graphQLBatch{
		endpoint: strings.TrimRight(baseURL, "/") + "/api/graphql",
		// GitLab documents the Bearer header for GraphQL.
		headers: map[string]string{"Authorization": "Bearer " + token},
		size:    GitLabBranchBatch,
		valid:   func(repo string) bool { return strings.Trim(repo, "/") != "" },
		field: func(i int, q BranchQuery, branches []string, vars map[string]any, decls *[]string) string {
			vars[fmt.Sprintf("p%d", i)] = strings.Trim(q.Repo, "/")
			*decls = append(*decls, fmt.Sprintf("$p%d:ID!", i))
			var refs strings.Builder
			for j, branch := range branches {
				v := fmt.Sprintf("q%d_%d", i, j)
				vars[v] = "refs/heads/" + branch
				*decls = append(*decls, "$"+v+":String!")
				fmt.Fprintf(&refs, " b%d:commit(ref:$%s){sha}", j, v)
			}
			return fmt.Sprintf(`r%d:project(fullPath:$p%d){repository{rootRef h:commit(ref:"HEAD"){sha}%s}}`, i, i, refs.String())
		},
		decode: decodeGitLabProject,
	}.branchHeads(ctx, queries)
}

func decodeGitLabProject(raw json.RawMessage, branches []string) (BranchHeads, bool) {
	project, ok := decodeFields(raw)
	if !ok {
		return BranchHeads{}, false
	}
	repo, ok := decodeFields(project["repository"])
	if !ok {
		return BranchHeads{}, false
	}
	type commit struct {
		SHA string `json:"sha"`
	}
	heads := BranchHeads{Heads: map[string]string{}}
	var root *string
	var head *commit
	if json.Unmarshal(repo["rootRef"], &root) == nil && root != nil && *root != "" &&
		json.Unmarshal(repo["h"], &head) == nil && head != nil && objectID(head.SHA) {
		heads.DefaultBranch = *root
		heads.Heads[*root] = head.SHA
	}
	for j, branch := range branches {
		var c *commit
		if json.Unmarshal(repo[fmt.Sprintf("b%d", j)], &c) == nil && c != nil && objectID(c.SHA) {
			heads.Heads[branch] = c.SHA
		}
	}
	return heads, true
}
