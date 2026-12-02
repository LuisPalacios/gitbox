package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// --- GitHub tests ---

func TestGitHubListRepos(t *testing.T) {
	repos := []githubRepo{
		{FullName: "user/repo1", Desc: "First", CloneURL: "https://github.com/user/repo1.git", SSHURL: "git@github.com:user/repo1.git", Private: false, Fork: false},
		{FullName: "user/repo2", Desc: "Second", CloneURL: "https://github.com/user/repo2.git", SSHURL: "git@github.com:user/repo2.git", Private: true, Fork: true, Archived: true},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(repos)
	}))
	defer srv.Close()

	gh := &GitHub{}
	// Use the test server URL as a GitHub Enterprise base URL.
	result, err := gh.ListRepos(context.Background(), srv.URL, "test-token", "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(result))
	}
	if result[0].FullName != "user/repo1" {
		t.Errorf("expected user/repo1, got %s", result[0].FullName)
	}
	if !result[1].Private {
		t.Error("expected repo2 to be private")
	}
	if !result[1].Fork {
		t.Error("expected repo2 to be a fork")
	}
	if !result[1].Archived {
		t.Error("expected repo2 to be archived")
	}
}

func TestGitHubPagination(t *testing.T) {
	page1 := make([]githubRepo, 100)
	for i := range page1 {
		page1[i] = githubRepo{FullName: fmt.Sprintf("user/repo%d", i)}
	}
	page2 := []githubRepo{
		{FullName: "user/repo100"},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		w.Header().Set("Content-Type", "application/json")
		if page == "" || page == "1" {
			json.NewEncoder(w).Encode(page1)
		} else {
			json.NewEncoder(w).Encode(page2)
		}
	}))
	defer srv.Close()

	gh := &GitHub{}
	result, err := gh.ListRepos(context.Background(), srv.URL, "tok", "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 101 {
		t.Fatalf("expected 101 repos, got %d", len(result))
	}
}

func TestGitHubAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad credentials", http.StatusUnauthorized)
	}))
	defer srv.Close()

	gh := &GitHub{}
	_, err := gh.ListRepos(context.Background(), srv.URL, "bad-token", "user")
	if err == nil {
		t.Fatal("expected error for bad auth")
	}
}

// --- Gitea tests ---

func TestGiteaListRepos(t *testing.T) {
	repos := []giteaRepo{
		{FullName: "me/project1", Desc: "Project", CloneURL: "https://git.example.com/me/project1.git", SSHURL: "git@git.example.com:me/project1.git"},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(repos)
	}))
	defer srv.Close()

	gt := &Gitea{}
	result, err := gt.ListRepos(context.Background(), srv.URL, "test-token", "testuser")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(result))
	}
	if result[0].FullName != "me/project1" {
		t.Errorf("expected me/project1, got %s", result[0].FullName)
	}
}

// --- GitLab tests ---

func TestGitLabListRepos(t *testing.T) {
	projects := []gitlabProject{
		{PathWithNS: "group/project1", Desc: "Proj", HTTPURL: "https://gitlab.com/group/project1.git", SSHURL: "git@gitlab.com:group/project1.git", Visibility: "private"},
		{PathWithNS: "group/project2", Desc: "Fork", HTTPURL: "https://gitlab.com/group/project2.git", Visibility: "public", ForkedFrom: &struct {
			ID int `json:"id"`
		}{ID: 42}},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// No next page.
		json.NewEncoder(w).Encode(projects)
	}))
	defer srv.Close()

	gl := &GitLab{}
	result, err := gl.ListRepos(context.Background(), srv.URL, "test-token", "user")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(result))
	}
	if !result[0].Private {
		t.Error("expected project1 to be private")
	}
	if !result[1].Fork {
		t.Error("expected project2 to be a fork")
	}
	if result[1].Private {
		t.Error("expected project2 to be public")
	}
}

// --- Bitbucket tests ---

func TestBitbucketListRepos(t *testing.T) {
	resp := bitbucketResponse{
		Values: []bitbucketRepo{
			{
				FullName: "user/repo1",
				Desc:     "First",
				IsPriv:   true,
				Links: struct {
					Clone []struct {
						Name string `json:"name"`
						Href string `json:"href"`
					} `json:"clone"`
				}{
					Clone: []struct {
						Name string `json:"name"`
						Href string `json:"href"`
					}{
						{Name: "https", Href: "https://bitbucket.org/user/repo1.git"},
						{Name: "ssh", Href: "git@bitbucket.org:user/repo1.git"},
					},
				},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	// Override the Bitbucket API URL by using the test server directly.
	// We test with a custom URL since Bitbucket hardcodes api.bitbucket.org.
	// For unit testing, we test the response parsing via a direct HTTP call.
	bb := &Bitbucket{}
	_ = bb // Bitbucket hardcodes the API URL, so we test parsing separately.

	// Test the HTTP parsing directly.
	var result bitbucketResponse
	_, err := doGet(context.Background(), srv.URL, nil, &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Values) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(result.Values))
	}
	if result.Values[0].FullName != "user/repo1" {
		t.Errorf("expected user/repo1, got %s", result.Values[0].FullName)
	}
}

// The Bitbucket account's user name is the workspace that discovery lists:
// ListRepos pages through /2.0/repositories/<workspace>, and a name that is
// not a workspace is a not-found error (#533).
func TestBitbucketListReposListsTheWorkspace(t *testing.T) {
	const page1 = "https://api.bitbucket.org/2.0/repositories/team-space?pagelen=100"
	const page2 = page1 + "&page=2"
	var requests []string
	SetDoerForTest(t, doerFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.URL.String())
		status, body := http.StatusOK, ""
		switch req.URL.String() {
		case page1:
			body = `{"values":[{"full_name":"team-space/one","description":"First","is_private":true,` +
				`"links":{"clone":[{"name":"https","href":"https://bitbucket.org/team-space/one.git"},` +
				`{"name":"ssh","href":"git@bitbucket.org:team-space/one.git"}]}}],"next":"` + page2 + `"}`
		case page2:
			body = `{"values":[{"full_name":"team-space/two","parent":{"full_name":"other/two"}}]}`
		default:
			status, body = http.StatusNotFound, `{"type":"error","error":{"message":"not found"}}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	b := &Bitbucket{}
	repos, err := b.ListRepos(t.Context(), "https://bitbucket.org", "fixture-api-token", "team-space")
	if err != nil {
		t.Fatalf("ListRepos = %v", err)
	}
	want := []RemoteRepo{
		{FullName: "team-space/one", Description: "First", Private: true,
			CloneHTTPS: "https://bitbucket.org/team-space/one.git", CloneSSH: "git@bitbucket.org:team-space/one.git"},
		{FullName: "team-space/two", Fork: true},
	}
	if !slices.Equal(repos, want) {
		t.Fatalf("ListRepos = %+v, want %+v", repos, want)
	}
	if !slices.Equal(requests, []string{page1, page2}) {
		t.Fatalf("requests = %v, want both pages of the workspace", requests)
	}

	if _, err := b.ListRepos(t.Context(), "https://bitbucket.org", "fixture-api-token", "login-name"); !IsNotFound(err) {
		t.Fatalf("ListRepos for a name that is not a workspace = %v, want not found", err)
	}
}

// --- Token guide tests ---

func TestTokenSetupGuide(t *testing.T) {
	providers := []struct {
		name   string
		url    string
		path   string
		scopes []string
	}{
		{"github", "https://github.com", "/settings/tokens/new", []string{"repo", "read:org"}},
		{"gitlab", "https://gitlab.com", "/-/user_settings/personal_access_tokens", []string{"api"}},
		{"gitea", "https://git.example.com", "/user/settings/applications", []string{"repository", "user", "organization"}},
		{"forgejo", "https://git.example.com", "/user/settings/applications", []string{"repository", "user", "organization"}},
		{"bitbucket", "https://id.atlassian.com", "/manage-profile/security/api-tokens", []string{"read:user:bitbucket", "read:workspace:bitbucket", "read:repository:bitbucket", "write:repository:bitbucket", "admin:repository:bitbucket"}},
	}

	for _, tt := range providers {
		t.Run(tt.name, func(t *testing.T) {
			if got := TokenCreationURL(tt.name, tt.url+"/"); got != tt.url+tt.path {
				t.Errorf("TokenCreationURL = %q, want %q", got, tt.url+tt.path)
			}
			scopes := TokenRequiredScopes(tt.name)
			for _, s := range tt.scopes {
				if !contains(scopes, s) {
					t.Errorf("scopes for %s should name %q: %q", tt.name, s, scopes)
				}
			}
		})
	}
	if TokenCreationURL("unknown", "https://example.com") != "" {
		t.Error("unknown provider should have no creation URL")
	}
	// Bitbucket Cloud creates API tokens in the Atlassian account, never on
	// the retired app password page (#525).
	if got := TokenCreationURL("bitbucket", "https://bitbucket.org"); got != "https://id.atlassian.com/manage-profile/security/api-tokens" {
		t.Errorf("Bitbucket TokenCreationURL = %q, want the Atlassian API token page", got)
	}
	if strings.Contains(strings.ToLower(TokenRequiredScopes("bitbucket")), "app password") {
		t.Error("Bitbucket scopes should not mention app passwords")
	}
}

// A Bitbucket API token authenticates every API call as a Bearer token, with
// no username or email, and a rejected token is a credential error that
// carries no secret (#525).
func TestBitbucketAPITokenAuth(t *testing.T) {
	const token = "fixture-api-token"
	var reject bool
	var paths []string
	SetDoerForTest(t, doerFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "api.bitbucket.org" {
			t.Fatalf("unexpected Bitbucket request to %v", req.URL)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("%s %s Authorization = %q, want the Bearer API token", req.Method, req.URL.Path, got)
		}
		paths = append(paths, req.Method+" "+req.URL.Path)
		status, body := http.StatusOK, `{"values":[]}`
		switch {
		case reject:
			status, body = http.StatusUnauthorized, `{"type":"error","error":{"message":"`+token+` is invalid"}}`
		case req.Method == http.MethodPost:
			status, body = http.StatusCreated, `{}`
		case strings.HasPrefix(req.URL.Path, "/2.0/repositories/me/"):
			body = `{"full_name":"me/repo"}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	ctx := t.Context()
	b := &Bitbucket{}
	if _, err := CheckAuth(ctx, "bitbucket", "https://bitbucket.org", token, "me"); err != nil {
		t.Fatalf("CheckAuth = %v", err)
	}
	if _, err := b.ListRepos(ctx, "", token, "me"); err != nil {
		t.Fatalf("ListRepos = %v", err)
	}
	if _, err := b.ListUserOrgs(ctx, "", token, "me"); err != nil {
		t.Fatalf("ListUserOrgs = %v", err)
	}
	if ok, err := b.RepoExists(ctx, "", token, "me", "", "repo"); err != nil || !ok {
		t.Fatalf("RepoExists = %v, %v", ok, err)
	}
	if err := b.CreateRepo(ctx, "", token, "me", "", "new", "", true); err != nil {
		t.Fatalf("CreateRepo = %v", err)
	}
	if len(paths) != 5 {
		t.Fatalf("requests = %v, want one per call", paths)
	}
	if paths[2] != "GET /2.0/user/workspaces" {
		t.Errorf("ListUserOrgs request = %q, want GET /2.0/user/workspaces", paths[2])
	}

	reject = true
	_, err := CheckAuth(ctx, "bitbucket", "https://bitbucket.org", token, "me")
	if !IsUnauthorized(err) {
		t.Fatalf("CheckAuth with a rejected token = %v, want an unauthorized credential error", err)
	}
	if strings.Contains(err.Error(), token) {
		t.Fatalf("the error names the token: %v", err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && searchString(s, sub)
}

func searchString(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// --- GitHub RepoCreator tests ---

func TestGitHubCreateRepo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v3/user/repos" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Error("missing auth")
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"full_name":"user/new-repo"}`))
	}))
	defer srv.Close()

	gh := &GitHub{}
	if err := gh.CreateRepo(context.Background(), srv.URL, "tok", "", "", "new-repo", "", true); err != nil {
		t.Fatalf("CreateRepo: %v", err)
	}
}

func TestGitHubRepoExists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/repos/user/exists" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"full_name":"user/exists"}`))
		} else {
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	gh := &GitHub{}
	exists, err := gh.RepoExists(context.Background(), srv.URL, "tok", "", "user", "exists")
	if err != nil {
		t.Fatalf("RepoExists: %v", err)
	}
	if !exists {
		t.Error("expected exists=true")
	}

	exists, err = gh.RepoExists(context.Background(), srv.URL, "tok", "", "user", "nope")
	if err != nil {
		t.Fatalf("RepoExists: %v", err)
	}
	if exists {
		t.Error("expected exists=false")
	}
}

// giteaTestHandler wraps a handler to also respond to the auth probe request
// that resolveAuth sends (GET /api/v1/user/repos?limit=1&page=1).
func giteaTestHandler(actual http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Auth probe — return empty array to confirm token works.
		if r.Method == "GET" && r.URL.Path == "/api/v1/user/repos" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`[]`))
			return
		}
		actual(w, r)
	}
}

// --- Gitea RepoCreator tests ---

func TestGiteaCreateRepo(t *testing.T) {
	srv := httptest.NewServer(giteaTestHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/user/repos" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"full_name":"user/new-repo"}`))
	}))
	defer srv.Close()

	gt := &Gitea{}
	if err := gt.CreateRepo(context.Background(), srv.URL, "tok", "user", "", "new-repo", "", true); err != nil {
		t.Fatalf("CreateRepo: %v", err)
	}
}

func TestGiteaRepoExists(t *testing.T) {
	srv := httptest.NewServer(giteaTestHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/repos/user/exists" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"full_name":"user/exists"}`))
		} else {
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	gt := &Gitea{}
	exists, err := gt.RepoExists(context.Background(), srv.URL, "tok", "user", "user", "exists")
	if err != nil {
		t.Fatalf("RepoExists: %v", err)
	}
	if !exists {
		t.Error("expected exists=true")
	}

	exists, err = gt.RepoExists(context.Background(), srv.URL, "tok", "user", "user", "nope")
	if err != nil {
		t.Fatalf("RepoExists: %v", err)
	}
	if exists {
		t.Error("expected exists=false")
	}
}

// --- GitLab RepoCreator tests ---

func TestGitLabCreateRepo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v4/projects" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("PRIVATE-TOKEN") != "tok" {
			t.Error("missing auth")
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id":123}`))
	}))
	defer srv.Close()

	gl := &GitLab{}
	if err := gl.CreateRepo(context.Background(), srv.URL, "tok", "", "", "new-project", "", true); err != nil {
		t.Fatalf("CreateRepo: %v", err)
	}
}

func TestGitLabRepoExists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Go's http server decodes %2F in path, so we see /api/v4/projects/user/exists
		if r.URL.Path == "/api/v4/projects/user/exists" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"path_with_namespace":"user/exists"}`))
		} else {
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	gl := &GitLab{}
	exists, err := gl.RepoExists(context.Background(), srv.URL, "tok", "", "user", "exists")
	if err != nil {
		t.Fatalf("RepoExists: %v", err)
	}
	if !exists {
		t.Error("expected exists=true")
	}

	exists, err = gl.RepoExists(context.Background(), srv.URL, "tok", "", "user", "nope")
	if err != nil {
		t.Fatalf("RepoExists: %v", err)
	}
	if exists {
		t.Error("expected exists=false")
	}
}

// --- Interface assertions ---

func TestGiteaImplementsRepoCreator(t *testing.T) {
	var _ RepoCreator = (*Gitea)(nil)
}

func TestGitHubImplementsRepoCreator(t *testing.T) {
	var _ RepoCreator = (*GitHub)(nil)
}

func TestGitLabImplementsRepoCreator(t *testing.T) {
	var _ RepoCreator = (*GitLab)(nil)
}

// --- PRLister tests ---

func TestGitHubListAccountPRs(t *testing.T) {
	// Two search queries expected: authored + review-requested. Mux on q= contents.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v3/search/issues" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		q := r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")
		if containsSub(q, "author:me") {
			w.Write([]byte(`{"items":[
				{"number":11,"title":"Feature A","html_url":"https://github.com/me/repo/pull/11","repository_url":"https://api.github.com/repos/me/repo","updated_at":"2026-04-19T10:00:00Z","draft":false,"user":{"login":"me"},"pull_request":{}},
				{"number":12,"title":"Draft WIP","html_url":"https://github.com/me/repo/pull/12","repository_url":"https://api.github.com/repos/me/repo","updated_at":"2026-04-20T10:00:00Z","draft":true,"user":{"login":"me"},"pull_request":{}}
			]}`))
			return
		}
		if containsSub(q, "review-requested:me") {
			w.Write([]byte(`{"items":[
				{"number":44,"title":"Please review","html_url":"https://github.com/org/api/pull/44","repository_url":"https://api.github.com/repos/org/api","updated_at":"2026-04-18T10:00:00Z","draft":false,"user":{"login":"teammate"},"pull_request":{}}
			]}`))
			return
		}
		t.Errorf("unexpected query: %s", q)
		http.Error(w, "unexpected", http.StatusBadRequest)
	}))
	defer srv.Close()

	gh := &GitHub{}
	res, err := gh.ListAccountPRs(context.Background(), srv.URL, "tok", "me", true)
	if err != nil {
		t.Fatalf("ListAccountPRs: %v", err)
	}

	if !res.Complete {
		t.Error("expected both searches to be complete")
	}
	mine := res.ByRepo["me/repo"]
	if got := len(mine.Authored); got != 2 {
		t.Errorf("authored in me/repo: got %d, want 2", got)
	}
	if !mine.Authored[1].IsDraft {
		t.Error("expected PR #12 to be marked draft")
	}
	other := res.ByRepo["org/api"]
	if got := len(other.ReviewRequested); got != 1 {
		t.Errorf("review-requested in org/api: got %d, want 1", got)
	}
	if other.ReviewRequested[0].Number != 44 {
		t.Errorf("review PR number: got %d", other.ReviewRequested[0].Number)
	}

	// includeDrafts=false should strip the draft: clause into the query.
	var caughtQ string
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		if containsSub(q, "author:me") {
			caughtQ = q
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"items":[]}`))
	}))
	defer srv2.Close()
	if _, err := gh.ListAccountPRs(context.Background(), srv2.URL, "tok", "me", false); err != nil {
		t.Fatalf("ListAccountPRs (no drafts): %v", err)
	}
	if !containsSub(caughtQ, "draft:false") {
		t.Errorf("expected draft:false in query, got %q", caughtQ)
	}
}

func TestGitLabListAccountPRs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/merge_requests" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		scope := r.URL.Query().Get("scope")
		reviewer := r.URL.Query().Get("reviewer_username")
		switch {
		case scope == "created_by_me":
			w.Write([]byte(`[
				{"iid":7,"title":"MR seven","web_url":"https://gitlab.com/group/proj/-/merge_requests/7","updated_at":"2026-04-20T09:00:00Z","draft":false,"author":{"username":"me"},"references":{"full":"group/proj!7"}}
			]`))
		case reviewer == "me":
			w.Write([]byte(`[
				{"iid":8,"title":"Review me","web_url":"https://gitlab.com/other/thing/-/merge_requests/8","updated_at":"2026-04-20T10:00:00Z","draft":false,"author":{"username":"teammate"},"references":{"full":"other/thing!8"}}
			]`))
		default:
			w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()

	gl := &GitLab{}
	res, err := gl.ListAccountPRs(context.Background(), srv.URL, "tok", "me", true)
	if err != nil {
		t.Fatalf("GitLab ListAccountPRs: %v", err)
	}
	if got := len(res.ByRepo["group/proj"].Authored); got != 1 {
		t.Errorf("authored group/proj: got %d, want 1", got)
	}
	if got := len(res.ByRepo["other/thing"].ReviewRequested); got != 1 {
		t.Errorf("review-requested other/thing: got %d, want 1", got)
	}
}

func TestGiteaListAccountPRs(t *testing.T) {
	srv := httptest.NewServer(giteaTestHandler(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/repos/issues/search" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("created_by") == "me" {
			w.Write([]byte(`[
				{"number":3,"title":"Mine","html_url":"https://git.example.com/me/project/pulls/3","updated_at":"2026-04-20T09:00:00Z","draft":false,"user":{"login":"me"},"repository":{"full_name":"me/project"},"pull_request":{}}
			]`))
			return
		}
		if r.URL.Query().Get("review_requested") == "true" {
			w.Write([]byte(`[
				{"number":4,"title":"Review","html_url":"https://git.example.com/other/lib/pulls/4","updated_at":"2026-04-20T10:00:00Z","draft":false,"user":{"login":"teammate"},"repository":{"full_name":"other/lib"},"pull_request":{}}
			]`))
			return
		}
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	gt := &Gitea{}
	res, err := gt.ListAccountPRs(context.Background(), srv.URL, "tok", "me", true)
	if err != nil {
		t.Fatalf("Gitea ListAccountPRs: %v", err)
	}
	if !res.Complete {
		t.Error("expected both paginated searches to be complete")
	}
	if len(res.ByRepo["me/project"].Authored) != 1 {
		t.Errorf("authored me/project: %d", len(res.ByRepo["me/project"].Authored))
	}
	if len(res.ByRepo["other/lib"].ReviewRequested) != 1 {
		t.Errorf("review other/lib: %d", len(res.ByRepo["other/lib"].ReviewRequested))
	}
}

func TestPRListerInterface(t *testing.T) {
	var _ PRLister = (*GitHub)(nil)
	var _ PRLister = (*GitLab)(nil)
	var _ PRLister = (*Gitea)(nil)
}

func containsSub(s, sub string) bool { return contains(s, sub) }

// --- ByName factory tests ---

func TestByName(t *testing.T) {
	valid := []string{"github", "gitea", "forgejo", "gitlab", "bitbucket"}
	for _, name := range valid {
		p, err := ByName(name)
		if err != nil {
			t.Errorf("ByName(%q) returned error: %v", name, err)
		}
		if p == nil {
			t.Errorf("ByName(%q) returned nil", name)
		}
	}

	_, err := ByName("generic")
	if err == nil {
		t.Error("ByName(generic) should return error")
	}

	_, err = ByName("unknown")
	if err == nil {
		t.Error("ByName(unknown) should return error")
	}
}

func TestGitHubPRCompleteness(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(*http.Request, http.ResponseWriter)
		pages int
	}{
		{"search incomplete", func(_ *http.Request, w http.ResponseWriter) {
			fmt.Fprint(w, `{"incomplete_results":true,"items":[]}`)
		}, 1},
		{"search capped", func(_ *http.Request, w http.ResponseWriter) {
			w.Header().Set("Link", `<https://example.invalid/page>; rel="next"`)
			fmt.Fprint(w, `{"total_count":500,"items":[]}`)
		}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Query().Get("q"), "author:me") {
					hits.Add(1)
					tc.start(r, w)
					return
				}
				fmt.Fprint(w, `{"items":[]}`)
			}))
			defer server.Close()
			result, err := (&GitHub{}).ListAccountPRs(t.Context(), server.URL, "token", "me", true)
			if err != nil || result.Complete || hits.Load() != int32(tc.pages) {
				t.Fatalf("complete=%v, pages=%d, err=%v; want incomplete, %d pages", result.Complete, hits.Load(), err, tc.pages)
			}
		})
	}
}

func TestGitLabPRPagination(t *testing.T) {
	for _, tc := range []struct {
		name       string
		pages      int
		want       int
		isComplete bool
	}{
		{"three pages", 3, 3, true},
		{"cap", 11, 10, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("scope") != "created_by_me" {
					fmt.Fprint(w, "[]")
					return
				}
				page, err := strconv.Atoi(r.URL.Query().Get("page"))
				if err != nil || page < 1 || page > tc.want {
					t.Errorf("unexpected request for page %q", r.URL.Query().Get("page"))
				}
				if page < tc.pages {
					w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
				}
				fmt.Fprintf(w, `[{"iid":%d,"references":{"full":"group/project!%d"}}]`, page, page)
			}))
			defer server.Close()
			result, err := (&GitLab{}).ListAccountPRs(t.Context(), server.URL, "token", "user", true)
			if err != nil || result.Complete != tc.isComplete {
				t.Fatalf("complete=%v, err=%v; want complete=%v", result.Complete, err, tc.isComplete)
			}
			prs := result.ByRepo["group/project"].Authored
			if len(prs) != tc.want || prs[tc.want-1].Number != tc.want {
				t.Fatalf("PRs = %+v; want %d pages in order", prs, tc.want)
			}
		})
	}
}

func TestGitLabOrgPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "1":
			w.Header().Set("X-Next-Page", "3")
			fmt.Fprint(w, `[{"full_path":"first"}]`)
		case "3":
			fmt.Fprint(w, `[{"full_path":"last"}]`)
		default:
			t.Errorf("unexpected page %s", r.URL.Query().Get("page"))
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	result, err := (&GitLab{}).ListUserOrgs(t.Context(), server.URL, "token", "user")
	if err != nil || !result.Complete || !slices.Equal(result.Names, []string{"first", "last"}) {
		t.Fatalf("result=%+v, err=%v; want complete with first and last names", result, err)
	}
}

// Bitbucket lists workspaces through GET /2.0/user/workspaces, whose values
// wrap each workspace in a workspace_access object; the retired
// /2.0/user/permissions/workspaces answers 404 (#538).
func TestBitbucketOrgPagination(t *testing.T) {
	var hits int
	SetDoerForTest(t, doerFunc(func(req *http.Request) (*http.Response, error) {
		hits++
		if req.URL.Host != "api.bitbucket.org" || req.Header.Get("Authorization") == "" {
			t.Fatalf("unexpected Bitbucket request to %v", req.URL)
		}
		if req.Method != http.MethodGet || req.URL.Path != "/2.0/user/workspaces" {
			t.Fatalf("request = %s %s, want GET /2.0/user/workspaces", req.Method, req.URL.Path)
		}
		page := req.URL.Query().Get("page")
		var body string
		switch page {
		case "":
			if got := req.URL.Query().Get("pagelen"); got != "100" {
				t.Errorf("pagelen = %q, want 100", got)
			}
			body = `{"pagelen":100,"page":1,"values":[{"type":"workspace_access","administrator":true,"workspace":{"type":"workspace_base","slug":"first","uuid":"{1}"}},{"type":"workspace_access","administrator":false,"workspace":{"type":"workspace_base","slug":"me","uuid":"{2}"}}],"next":"https://api.bitbucket.org/2.0/user/workspaces?pagelen=100&page=2"}`
		case "2":
			body = `{"pagelen":100,"page":2,"values":[{"type":"workspace_access","administrator":false,"workspace":{"type":"workspace_base","slug":"last","uuid":"{3}"}}]}`
		default:
			t.Fatalf("unexpected page %q", page)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	got, err := (&Bitbucket{}).ListUserOrgs(t.Context(), "", "token", "me")
	if err != nil || hits != 2 || !got.Complete || !slices.Equal(got.Names, []string{"first", "last"}) {
		t.Fatalf("result=%+v, hits=%d, err=%v; want two pages and both workspace names", got, hits, err)
	}
}
