package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeRepo is what the fake GraphQL server knows about one repository.
type fakeRepo struct {
	def   string
	heads map[string]string
	issue string // GitHub error type to report instead of the repository
}

func sha(n int) string { return fmt.Sprintf("%040x", n) }

// graphQLServer answers branch-head queries of GitHub (gitlab false) or
// GitLab from repos, counting requests. reply, when set, answers instead.
type graphQLServer struct {
	gitlab   bool
	repos    map[string]fakeRepo
	requests atomic.Int32
	reply    func(w http.ResponseWriter, n int32) bool
	t        *testing.T
}

func (s *graphQLServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	n := s.requests.Add(1)
	if r.Method != http.MethodPost || r.URL.Path != "/api/graphql" {
		s.t.Errorf("request %s %s", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != "Bearer tok" {
		s.t.Errorf("Authorization = %q", got)
	}
	if s.reply != nil && s.reply(w, n) {
		return
	}
	var req struct {
		Query     string            `json:"query"`
		Variables map[string]string `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.t.Fatal(err)
	}
	data := map[string]any{}
	var issues []map[string]any
	for i := 0; ; i++ {
		var full string
		if s.gitlab {
			p, ok := req.Variables[fmt.Sprintf("p%d", i)]
			if !ok {
				break
			}
			full = p
		} else {
			o, ok := req.Variables[fmt.Sprintf("o%d", i)]
			if !ok {
				break
			}
			full = o + "/" + req.Variables[fmt.Sprintf("n%d", i)]
		}
		if strings.Contains(req.Query, full) {
			s.t.Errorf("query text names a repository: %s", req.Query)
		}
		alias := fmt.Sprintf("r%d", i)
		repo, ok := s.repos[full]
		if !ok || repo.issue != "" {
			data[alias] = nil
			if repo.issue != "" {
				issues = append(issues, map[string]any{"type": repo.issue, "path": []string{alias}, "message": "Could not resolve " + full})
			}
			continue
		}
		fields := map[string]any{}
		for j := 0; ; j++ {
			ref, ok := req.Variables[fmt.Sprintf("q%d_%d", i, j)]
			if !ok {
				break
			}
			head, ok := repo.heads[strings.TrimPrefix(ref, "refs/heads/")]
			key := fmt.Sprintf("b%d", j)
			switch {
			case !ok:
				fields[key] = nil
			case s.gitlab:
				fields[key] = map[string]any{"sha": head}
			default:
				fields[key] = map[string]any{"target": map[string]any{"oid": head}}
			}
		}
		if s.gitlab {
			fields["rootRef"] = repo.def
			fields["h"] = map[string]any{"sha": repo.heads[repo.def]}
			data[alias] = map[string]any{"repository": fields}
		} else {
			fields["defaultBranchRef"] = map[string]any{"name": repo.def, "target": map[string]any{"oid": repo.heads[repo.def]}}
			data[alias] = fields
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "errors": issues})
}

func fleet(n int) (map[string]fakeRepo, []BranchQuery) {
	repos := map[string]fakeRepo{}
	var queries []BranchQuery
	for i := range n {
		name := fmt.Sprintf("org%d/repo%d", i%3, i)
		repos[name] = fakeRepo{def: "main", heads: map[string]string{"main": sha(i), "dev": sha(1000 + i)}}
		queries = append(queries, BranchQuery{Repo: name, Branches: []string{"dev", "dev", ""}})
	}
	return repos, queries
}

func branchHeadsOf(gitlab bool) func(baseURL string, qs []BranchQuery) []BranchHeads {
	return func(baseURL string, qs []BranchQuery) []BranchHeads {
		if gitlab {
			return (&GitLab{}).BranchHeads(context.Background(), baseURL, "tok", "u", qs)
		}
		return (&GitHub{}).BranchHeads(context.Background(), baseURL, "tok", "u", qs)
	}
}

func TestBranchHeadsBatches(t *testing.T) {
	for _, tc := range []struct {
		name   string
		gitlab bool
		n      int
		want   int32
	}{
		{"github", false, 120, 3},
		{"github one batch", false, GitHubBranchBatch, 1},
		{"gitlab", true, 45, 3},
		{"gitlab one batch", true, GitLabBranchBatch, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repos, queries := fleet(tc.n)
			srv := &graphQLServer{gitlab: tc.gitlab, repos: repos, t: t}
			ts := httptest.NewServer(srv)
			defer ts.Close()
			got := branchHeadsOf(tc.gitlab)(ts.URL, queries)
			if n := srv.requests.Load(); n != tc.want {
				t.Errorf("requests = %d, want %d", n, tc.want)
			}
			if len(got) != len(queries) {
				t.Fatalf("answers = %d, want %d", len(got), len(queries))
			}
			for i, h := range got {
				if h.Err != nil || h.DefaultBranch != "main" || h.Heads["main"] != sha(i) || h.Heads["dev"] != sha(1000+i) || len(h.Heads) != 2 {
					t.Fatalf("answer %d = %+v", i, h)
				}
			}
		})
	}
}

func TestBranchHeadsPartial(t *testing.T) {
	for _, gitlab := range []bool{false, true} {
		t.Run(fmt.Sprintf("gitlab=%v", gitlab), func(t *testing.T) {
			repos, queries := fleet(4)
			repos["org1/repo1"] = fakeRepo{issue: "NOT_FOUND"}
			if !gitlab {
				repos["org2/repo2"] = fakeRepo{issue: "FORBIDDEN"}
			} else {
				delete(repos, "org2/repo2") // GitLab answers null without an error
			}
			queries[3].Branches = []string{"gone"}
			queries = append(queries, BranchQuery{Repo: ""})
			srv := &graphQLServer{gitlab: gitlab, repos: repos, t: t}
			ts := httptest.NewServer(srv)
			defer ts.Close()
			got := branchHeadsOf(gitlab)(ts.URL, queries)
			if srv.requests.Load() != 1 {
				t.Errorf("requests = %d", srv.requests.Load())
			}
			if got[0].Err != nil || got[0].Heads["dev"] != sha(1000) {
				t.Errorf("answered repo = %+v", got[0])
			}
			if c := ErrorClass(got[1].Err); c != ClassNotFound {
				t.Errorf("missing repo class = %q", c)
			}
			wantInvisible := ClassForbidden
			if gitlab {
				wantInvisible = ClassNotFound
			}
			if c := ErrorClass(got[2].Err); c != wantInvisible {
				t.Errorf("invisible repo class = %q, want %q", c, wantInvisible)
			}
			if h := got[3]; h.Err != nil || h.Heads["main"] != sha(3) {
				t.Errorf("repo with a missing branch = %+v", h)
			} else if _, ok := h.Heads["gone"]; ok {
				t.Error("a missing branch must be absent")
			}
			if c := ErrorClass(got[4].Err); c != ClassNotFound {
				t.Errorf("invalid repo path class = %q", c)
			}
		})
	}
}

func TestBranchHeadsStopsAfterRateLimitOrAuth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply func(w http.ResponseWriter, n int32) bool
		want  ProviderClass
		reqs  int32
	}{
		{"graphql rate limit", func(w http.ResponseWriter, _ int32) bool {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(time.Minute).Unix()))
			_, _ = w.Write([]byte(`{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded"}]}`))
			return true
		}, ClassRateLimited, 1},
		{"remaining zero without data", func(w http.ResponseWriter, _ int32) bool {
			w.Header().Set("X-RateLimit-Remaining", "0")
			_, _ = w.Write([]byte(`{"data":null,"errors":[{"message":"x"}]}`))
			return true
		}, ClassRateLimited, 1},
		{"http 429", func(w http.ResponseWriter, _ int32) bool {
			w.WriteHeader(http.StatusTooManyRequests)
			return true
		}, ClassRateLimited, 1},
		{"http 401", func(w http.ResponseWriter, _ int32) bool {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}, ClassUnauthorized, 1},
		{"server error does not stop", func(w http.ResponseWriter, n int32) bool {
			if n == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return true
			}
			return false
		}, ClassServerError, 3},
		{"schema error does not stop", func(w http.ResponseWriter, n int32) bool {
			if n == 1 {
				_, _ = w.Write([]byte(`{"errors":[{"message":"Field 'commit' doesn't exist"}]}`))
				return true
			}
			return false
		}, ClassUnknown, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repos, queries := fleet(2*GitHubBranchBatch + 1)
			srv := &graphQLServer{repos: repos, reply: tc.reply, t: t}
			ts := httptest.NewServer(srv)
			defer ts.Close()
			got := branchHeadsOf(false)(ts.URL, queries)
			if n := srv.requests.Load(); n != tc.reqs {
				t.Errorf("requests = %d, want %d", n, tc.reqs)
			}
			if c := ErrorClass(got[0].Err); c != tc.want {
				t.Errorf("first batch class = %q, want %q", c, tc.want)
			}
			last := got[len(got)-1]
			if tc.reqs == 1 {
				if c := ErrorClass(last.Err); c != tc.want {
					t.Errorf("stopped batch class = %q, want %q", c, tc.want)
				}
			} else if last.Err != nil {
				t.Errorf("later batch = %v, want an answer", last.Err)
			}
			if tc.name == "graphql rate limit" {
				if e, _ := errors.AsType[*ProviderError](got[0].Err); e.RetryAfter <= 0 {
					t.Errorf("RetryAfter = %v", e.RetryAfter)
				}
			}
		})
	}
}

func TestBranchHeadsErrorsCarryNoSecrets(t *testing.T) {
	const (
		token      = "gbx-canary-token-434"
		bodyCanary = "graphql-body-canary"
	)
	replies := []func(w http.ResponseWriter){
		func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"errors":[{"message":"` + bodyCanary + ` ` + token + `","path":["r0"],"type":"NOT_FOUND"}],"data":{"r0":null}}`))
		},
		func(w http.ResponseWriter) {
			_, _ = w.Write([]byte(`{"errors":[{"message":"` + bodyCanary + `"}]}`))
		},
		func(w http.ResponseWriter) { w.WriteHeader(401); _, _ = w.Write([]byte(bodyCanary + token)) },
		func(w http.ResponseWriter) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(403)
			_, _ = w.Write([]byte(bodyCanary))
		},
		func(w http.ResponseWriter) { w.WriteHeader(500); _, _ = w.Write([]byte(bodyCanary)) },
		func(w http.ResponseWriter) { _, _ = w.Write([]byte(bodyCanary)) }, // not JSON
	}
	for i, reply := range replies {
		var sawToken atomic.Bool
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Positive control: the token really reaches the server.
			sawToken.Store(strings.Contains(r.Header.Get("Authorization"), token))
			reply(w)
		}))
		base := ts.URL + "/secret-path?private_token=" + token
		for _, got := range [][]BranchHeads{
			(&GitHub{}).BranchHeads(context.Background(), base, token, "u", []BranchQuery{{Repo: "secret-org/secret-repo", Branches: []string{"secret-branch"}}}),
			(&GitLab{}).BranchHeads(context.Background(), base, token, "u", []BranchQuery{{Repo: "secret-org/secret-repo", Branches: []string{"secret-branch"}}}),
		} {
			if got[0].Err == nil {
				t.Fatalf("reply %d: expected an error", i)
			}
			text := fmt.Sprintf("%v %+v", got[0].Err, got[0].Err)
			for _, secret := range []string{token, bodyCanary, "secret-path", "private_token", "secret-org", "secret-repo", "secret-branch", "graphql"} {
				if strings.Contains(text, secret) {
					t.Errorf("reply %d: error leaks %q: %s", i, secret, text)
				}
			}
		}
		if !sawToken.Load() {
			t.Errorf("reply %d: the request did not carry the token", i)
		}
		ts.Close()
	}
	// A server that is gone: the transport error names only the host.
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close()
	got := (&GitHub{}).BranchHeads(context.Background(), ts.URL+"/x?private_token="+token, token, "u", []BranchQuery{{Repo: "o/r"}})
	if text := got[0].Err.Error(); strings.Contains(text, token) || strings.Contains(text, "private_token") {
		t.Errorf("transport error leaks: %s", text)
	}
}

func TestBranchHeadsDropsInvalidCommits(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"r0":{"defaultBranchRef":{"name":"main","target":{"oid":"NOT-A-SHA"}},"b0":{"target":{"oid":"` + strings.Repeat("A", 40) + `"}}}}}`))
	}))
	defer ts.Close()
	got := (&GitHub{}).BranchHeads(context.Background(), ts.URL, "tok", "u", []BranchQuery{{Repo: "o/r", Branches: []string{"x"}}})
	if got[0].Err != nil || got[0].DefaultBranch != "" || len(got[0].Heads) != 0 {
		t.Errorf("invalid commits taken: %+v", got[0])
	}
}

func TestGitHubGraphQLEndpoint(t *testing.T) {
	g := &GitHub{}
	for base, want := range map[string]string{
		"":                     "https://api.github.com/graphql",
		"https://github.com":   "https://api.github.com/graphql",
		"https://ghe.example/": "https://ghe.example/api/graphql",
	} {
		if got := g.graphQLEndpoint(base); got != want {
			t.Errorf("endpoint(%q) = %q, want %q", base, got, want)
		}
	}
}

// WithRequestTimeout bounds each request, not the call: a GitLab account of
// three chunks, each under the bound and together over it, gets every
// answer. A request that reaches the bound stops the batch, so a server
// that never answers costs one bound, not one per chunk.
func TestBranchHeadsRequestTimeoutPerChunk(t *testing.T) {
	const bound = time.Second
	repos, queries := fleet(2*GitLabBranchBatch + 5)
	srv := &graphQLServer{gitlab: true, repos: repos, t: t}
	srv.reply = func(http.ResponseWriter, int32) bool {
		time.Sleep(2 * bound / 5)
		return false
	}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	ctx := WithRequestTimeout(context.Background(), bound)
	began := time.Now()
	out := (&GitLab{}).BranchHeads(ctx, ts.URL, "tok", "u", queries)
	if took := time.Since(began); took <= bound {
		t.Fatalf("three chunks took %v; the test needs them over the bound %v together", took, bound)
	}
	if srv.requests.Load() != 3 {
		t.Fatalf("%d requests, want 3", srv.requests.Load())
	}
	for i, h := range out {
		if h.Err != nil || h.Heads["main"] == "" {
			t.Fatalf("query %d = %+v, want its answer", i, h)
		}
	}

	slow := &graphQLServer{gitlab: true, repos: repos, t: t}
	release := make(chan struct{})
	slow.reply = func(http.ResponseWriter, int32) bool {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
		return true
	}
	ts2 := httptest.NewServer(slow)
	defer ts2.Close()
	defer close(release) // before Close, which waits for the held handler
	began = time.Now()
	out = (&GitLab{}).BranchHeads(ctx, ts2.URL, "tok", "u", queries)
	if took := time.Since(began); took > 3*bound {
		t.Fatalf("a server that never answers held the batch %v, want about one bound (%v)", took, bound)
	}
	if n := slow.requests.Load(); n != 1 {
		t.Fatalf("%d requests to a server that timed out, want 1", n)
	}
	for i, h := range out {
		if ErrorClass(h.Err) != ClassTimeout {
			t.Fatalf("query %d = %v, want a timeout", i, h.Err)
		}
	}
}
