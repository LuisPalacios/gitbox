package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/git/testutil"
	"github.com/LuisPalacios/gitbox/pkg/provider"
)

func oid(n int) string { return fmt.Sprintf("%040x", n) }

// forge is a fake GitHub (gitlab false) or GitLab GraphQL endpoint. Every
// repository has main and feature; heads overrides a branch's commit, and
// a repository in gone is missing.
type forge struct {
	gitlab   bool
	heads    map[string]string // "repo branch" -> commit
	gone     map[string]bool
	requests atomic.Int32
}

func (f *forge) head(repo, branch string) (string, bool) {
	if c, ok := f.heads[repo+" "+branch]; ok {
		return c, c != ""
	}
	switch branch {
	case "main":
		return oid(1), true
	case "feature":
		return oid(2), true
	}
	return "", false
}

func (f *forge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)
	var req struct {
		Variables map[string]string `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	data := map[string]any{}
	for i := 0; ; i++ {
		repo, ok := req.Variables[fmt.Sprintf("p%d", i)]
		if !f.gitlab {
			var owner string
			owner, ok = req.Variables[fmt.Sprintf("o%d", i)]
			repo = owner + "/" + req.Variables[fmt.Sprintf("n%d", i)]
		}
		if !ok {
			break
		}
		alias := fmt.Sprintf("r%d", i)
		if f.gone[repo] {
			data[alias] = nil
			continue
		}
		fields := map[string]any{}
		for j := 0; ; j++ {
			ref, ok := req.Variables[fmt.Sprintf("q%d_%d", i, j)]
			if !ok {
				break
			}
			c, ok := f.head(repo, strings.TrimPrefix(ref, "refs/heads/"))
			fields[fmt.Sprintf("b%d", j)] = nil
			if ok && f.gitlab {
				fields[fmt.Sprintf("b%d", j)] = map[string]any{"sha": c}
			} else if ok {
				fields[fmt.Sprintf("b%d", j)] = map[string]any{"target": map[string]any{"oid": c}}
			}
		}
		def, _ := f.head(repo, "main")
		if f.gitlab {
			fields["rootRef"], fields["h"] = "main", map[string]any{"sha": def}
			data[alias] = map[string]any{"repository": fields}
		} else {
			fields["defaultBranchRef"] = map[string]any{"name": "main", "target": map[string]any{"oid": def}}
			data[alias] = fields
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

// noGit fails the test on any git command.
func noGit(t *testing.T) {
	git.SetRunnerForTest(t, testutil.RunnerFunc(func(_ context.Context, req git.Request) (git.Result, error) {
		t.Errorf("unexpected git %v", req.Args)
		return git.Result{ExitCode: -1}, fmt.Errorf("no git in this test")
	}))
}

func syncedClone(i int, account string) freshness.Clone {
	return freshness.Clone{
		ID: fmt.Sprintf("c%d", i), Account: account, Repo: fmt.Sprintf("org/repo%d", i),
		Local: freshness.Local{OK: true, Branch: "feature", UpstreamRemote: "origin", UpstreamBranch: "feature",
			Origin: map[string]string{"main": oid(1), "feature": oid(2)}},
		LastFetch: time.Now().Add(-time.Hour),
	}
}

func TestBatchRequestsAndNoGit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider string
		n        int
		batch    int
	}{
		{"github", "github", 120, provider.GitHubBranchBatch},
		{"gitlab", "gitlab", 45, provider.GitLabBranchBatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			noGit(t)
			f := &forge{gitlab: tc.provider == "gitlab"}
			srv := httptest.NewServer(f)
			defer srv.Close()
			in := freshness.Input{Now: time.Now(), Settings: freshness.Settings{MaxAge: 24 * time.Hour},
				Accounts: map[string]freshness.Mode{"acct": ModeFor(tc.provider, "tok")}}
			for i := range tc.n {
				in.Clones = append(in.Clones, syncedClone(i, "acct"))
			}
			src := newSources(t, map[string]Account{"acct": {Provider: tc.provider, URL: srv.URL, Username: "u", Token: "tok"}}, newTestLimiter(4))

			got := freshness.Check(context.Background(), in, src)
			want := int32((tc.n + tc.batch - 1) / tc.batch)
			if n := f.requests.Load(); n != want {
				t.Errorf("requests = %d, want ceil(%d/%d) = %d", n, tc.n, tc.batch, want)
			}
			for _, d := range got {
				if d.Reason != freshness.Unchanged {
					t.Fatalf("%s = %v, want unchanged", d.ID, d.Reason)
				}
			}

			// One new commit, one repository gone, one upstream deleted:
			// only those clones fetch, the rest of the batch still decides.
			f.heads = map[string]string{"org/repo3 main": oid(9), "org/repo7 feature": ""}
			f.gone = map[string]bool{"org/repo5": true}
			got = freshness.Check(context.Background(), in, src)
			for i, d := range got {
				want := freshness.Unchanged
				switch i {
				case 3:
					want = freshness.Changed
				case 5:
					want = freshness.NotVisible
				case 7:
					want = freshness.BranchMissing
				}
				if d.Reason != want {
					t.Errorf("%s = %v, want %v", d.ID, d.Reason, want)
				}
			}
		})
	}
}

func TestProviderFailuresFallBack(t *testing.T) {
	noGit(t)
	for _, tc := range []struct {
		status int
		header map[string]string
		want   freshness.Reason
	}{
		{http.StatusTooManyRequests, nil, freshness.RateLimited},
		{http.StatusUnauthorized, nil, freshness.ProviderFailed},
		{http.StatusBadGateway, nil, freshness.ProviderFailed},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range tc.header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(tc.status)
		}))
		in := freshness.Input{Now: time.Now(), Accounts: map[string]freshness.Mode{"acct": freshness.ModeBatch},
			Clones: []freshness.Clone{syncedClone(0, "acct")}}
		src := newSources(t, map[string]Account{"acct": {Provider: "github", URL: srv.URL, Token: "tok"}}, newTestLimiter(4))
		if got := freshness.Check(context.Background(), in, src); got[0].Reason != tc.want {
			t.Errorf("HTTP %d = %v, want %v", tc.status, got[0].Reason, tc.want)
		}
		srv.Close()
	}
	// A batch account whose token vanished never sends a request.
	in := freshness.Input{Now: time.Now(), Accounts: map[string]freshness.Mode{"acct": freshness.ModeBatch},
		Clones: []freshness.Clone{syncedClone(0, "acct")}}
	got := freshness.Check(context.Background(), in, newSources(t, map[string]Account{"acct": {Provider: "github"}}, newTestLimiter(4)))
	if got[0].Reason != freshness.ProviderFailed {
		t.Errorf("without a token = %v", got[0].Reason)
	}
}

func TestModeFor(t *testing.T) {
	for _, tc := range []struct {
		provider, token string
		want            freshness.Mode
	}{
		{"github", "tok", freshness.ModeBatch},
		{"gitlab", "tok", freshness.ModeBatch},
		{"github", "", freshness.ModeFetch},
		{"gitlab", "", freshness.ModeFetch},
		{"gitea", "", freshness.ModeQuery},
		{"gitea", "tok", freshness.ModeQuery},
		{"forgejo", "tok", freshness.ModeQuery},
		{"bitbucket", "", freshness.ModeQuery},
		{"generic", "", freshness.ModeQuery},
	} {
		if got := ModeFor(tc.provider, tc.token); got != tc.want {
			t.Errorf("ModeFor(%q, %q) = %v, want %v", tc.provider, tc.token, got, tc.want)
		}
	}
}

// --- lightweight queries against real local repositories ---

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+filepath.Join(dir, "no-gitconfig"),
		"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixture makes a bare origin with main and feature, a clone on feature
// tracking origin/feature that has fetched once, and a work copy that can
// push new commits.
func fixture(t *testing.T, root string) (clone, work string) {
	t.Helper()
	bare, work, clone := filepath.Join(root, "origin.git"), filepath.Join(root, "work"), filepath.Join(root, "clone")
	gitT(t, root, "init", "-q", "--bare", "-b", "main", bare)
	gitT(t, root, "clone", "-q", bare, work)
	gitT(t, work, "commit", "-q", "--allow-empty", "-m", "one")
	gitT(t, work, "push", "-q", "origin", "HEAD:main", "HEAD:feature")
	gitT(t, root, "clone", "-q", "-b", "feature", bare, clone)
	gitT(t, clone, "fetch", "-q", "origin")
	return clone, work
}

func TestQueryOnePerCloneAndNoFetch(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	root := t.TempDir()
	in := freshness.Input{Now: time.Now(), Settings: freshness.Settings{MaxAge: time.Hour},
		Accounts: map[string]freshness.Mode{"forge": ModeFor("gitea", "")}}
	var works []string
	for i := range 3 {
		dir := filepath.Join(root, fmt.Sprint(i))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		clone, work := fixture(t, dir)
		works = append(works, work)
		local, last := ReadClone(context.Background(), clone)
		if !local.OK || local.Branch != "feature" || local.UpstreamBranch != "feature" || last.IsZero() {
			t.Fatalf("ReadClone = %+v, %v", local, last)
		}
		in.Clones = append(in.Clones, freshness.Clone{ID: fmt.Sprint(i), Account: "forge", Path: clone, Local: local, LastFetch: last})
	}

	var mu sync.Mutex
	var commands []string
	previous := git.Default
	git.SetRunnerForTest(t, testutil.RunnerFunc(func(ctx context.Context, req git.Request) (git.Result, error) {
		mu.Lock()
		commands = append(commands, req.Args[0])
		mu.Unlock()
		return previous.Run(ctx, req)
	}))
	limiter := newTestLimiter(2)
	src := newSources(t, map[string]Account{"forge": {Provider: "gitea", URL: "https://forge.example"}}, limiter)

	check := func() []freshness.Decision {
		commands = nil
		return freshness.Check(context.Background(), in, src)
	}
	for _, d := range check() {
		if d.Reason != freshness.Unchanged {
			t.Errorf("clone %s = %v, want unchanged", d.ID, d.Reason)
		}
	}
	// Each clone's first query also reads its settings once, locally, for
	// SSH reuse (none on Windows); the later checks read nothing.
	counts := map[string]int{}
	for _, c := range commands {
		counts[c]++
	}
	if counts["ls-remote"] != 3 || counts["config"] > 3 || len(counts) > 2 || len(counts) == 2 && counts["config"] == 0 {
		t.Errorf("git commands = %v, want one ls-remote per clone, at most one config read each and no fetch", commands)
	}
	if runs := limiter.runs(); len(runs) != 3 || runs[0] != "forge" || runs[2] != "forge" {
		t.Errorf("limiter runs = %v, want three for account forge", runs)
	}

	// A new commit on clone 1's upstream: only clone 1 fetches.
	gitT(t, works[1], "commit", "-q", "--allow-empty", "-m", "two")
	gitT(t, works[1], "push", "-q", "origin", "HEAD:feature")
	for _, d := range check() {
		want := freshness.Unchanged
		if d.ID == "1" {
			want = freshness.Changed
		}
		if d.Reason != want {
			t.Errorf("clone %s = %v, want %v", d.ID, d.Reason, want)
		}
	}
	for _, c := range commands {
		if c != "ls-remote" {
			t.Errorf("unexpected git %s", c)
		}
	}

	// An origin that cannot be queried falls back to a fetch.
	gitT(t, in.Clones[2].Path, "remote", "set-url", "origin", filepath.Join(root, "missing.git"))
	if d := check(); d[2].Reason != freshness.QueryFailed {
		t.Errorf("unreachable origin = %v", d[2].Reason)
	}
}

// testLimiter runs work under a bound shared by every account and records
// the account of each run. refuse makes it run nothing.
type testLimiter struct {
	slots    chan struct{}
	refuse   error
	mu       sync.Mutex
	accounts []string
}

func newTestLimiter(n int) *testLimiter { return &testLimiter{slots: make(chan struct{}, n)} }

func (l *testLimiter) Run(ctx context.Context, account string, work func(context.Context) error) error {
	l.mu.Lock()
	l.accounts = append(l.accounts, account)
	l.mu.Unlock()
	if l.refuse != nil {
		return l.refuse
	}
	select {
	case l.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-l.slots }()
	return work(ctx)
}

func (l *testLimiter) runs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.accounts)
}

func newSources(t *testing.T, accounts map[string]Account, limiter Limiter) *Sources {
	t.Helper()
	s, err := New(accounts, limiter)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewRequiresALimiter(t *testing.T) {
	if s, err := New(nil, nil); err == nil || s != nil {
		t.Fatalf("New without a limiter = %v, %v; want an error", s, err)
	}
	// A nil Sources is a programming error too, but never a panic: every
	// clone falls back to a fetch.
	var none *Sources
	if got := none.Query(context.Background(), make([]freshness.Query, 2)); len(got) != 2 || got[1].Failure != freshness.Failed {
		t.Errorf("nil Sources Query = %+v", got)
	}
	if got := none.Batch(context.Background(), "a", make([]freshness.Query, 1)); len(got) != 1 || got[0].Failure != freshness.Failed {
		t.Errorf("nil Sources Batch = %+v", got)
	}
}

func TestQueryRunsThroughTheLimiter(t *testing.T) {
	var running, peak atomic.Int32
	git.SetRunnerForTest(t, testutil.RunnerFunc(func(context.Context, git.Request) (git.Result, error) {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		running.Add(-1)
		return git.Result{Stdout: []byte("ref: refs/heads/main\tHEAD\n" + oid(1) + "\tHEAD\n")}, nil
	}))
	queries := make([]freshness.Query, 12)
	for i := range queries {
		queries[i] = freshness.Query{ID: fmt.Sprint(i), Account: fmt.Sprintf("acct%d", i%2)}
	}
	limiter := newTestLimiter(3)
	got := newSources(t, nil, limiter).Query(context.Background(), queries)
	if p := peak.Load(); p > 3 || p < 2 {
		t.Errorf("peak concurrency = %d, want 2..3 under the limiter", p)
	}
	if runs := limiter.runs(); len(runs) != 12 || !slices.Contains(runs, "acct0") || !slices.Contains(runs, "acct1") {
		t.Errorf("limiter runs = %v", runs)
	}
	if got[0].Default != "main" || got[0].Branches["main"] != oid(1) {
		t.Errorf("answer = %+v", got[0])
	}

	// A limiter that refuses (the network guard says the server is down)
	// runs no git and makes the clone fall back.
	git.SetRunnerForTest(t, testutil.RunnerFunc(func(_ context.Context, req git.Request) (git.Result, error) {
		t.Errorf("unexpected git %v", req.Args)
		return git.Result{}, nil
	}))
	refusing := newTestLimiter(1)
	refusing.refuse = fmt.Errorf("server unreachable")
	in := freshness.Input{Now: time.Now(), Accounts: map[string]freshness.Mode{"forge": freshness.ModeQuery},
		Clones: []freshness.Clone{syncedClone(0, "forge")}}
	if d := freshness.Check(context.Background(), in, newSources(t, nil, refusing)); d[0].Reason != freshness.QueryFailed {
		t.Errorf("refused query = %v, want query_failed", d[0].Reason)
	}
}

func TestReadCloneFallbacks(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	clone, _ := fixture(t, t.TempDir())
	gitT(t, clone, "checkout", "-q", "--detach")
	if local, _ := ReadClone(context.Background(), clone); !local.OK || !local.Detached {
		t.Errorf("detached = %+v", local)
	}
	gitT(t, clone, "checkout", "-q", "feature")
	// An upstream whose remote-tracking ref is gone keeps its name, so the
	// policy can see the ref is missing.
	gitT(t, clone, "update-ref", "-d", "refs/remotes/origin/feature")
	local, _ := ReadClone(context.Background(), clone)
	if _, ok := local.Origin["feature"]; !local.OK || local.UpstreamRemote != "origin" || local.UpstreamBranch != "feature" || ok {
		t.Errorf("upstream ref gone = %+v", local)
	}
	// git maps no upstream for a merge ref outside the fetch refspec: the
	// clone then watches origin's default branch only.
	gitT(t, clone, "config", "branch.feature.merge", "refs/tags/v1")
	if local, _ := ReadClone(context.Background(), clone); !local.OK || local.UpstreamRemote != "" || local.UpstreamBranch != "" {
		t.Errorf("unmapped upstream = %+v", local)
	}
	if local, last := ReadClone(context.Background(), t.TempDir()); local.OK || !last.IsZero() {
		t.Errorf("not a clone = %+v, %v", local, last)
	}
}
