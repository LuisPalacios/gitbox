package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/provider"
)

// The fake answers exactly what provider.GitHub.BranchHeads sends: if the
// provider's request or its decoder drifts, the bench would measure the
// fallback instead of the quick check, and this test fails first.
func TestGraphQLFakeMatchesTheProvider(t *testing.T) {
	const mainSHA = "1111111111111111111111111111111111111111"
	const topicSHA = "2222222222222222222222222222222222222222"
	heads := map[string]map[string]string{
		"bench/alpha": {"main": mainSHA},
		"bench/beta":  {"main": mainSHA, "topic": topicSHA},
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/graphql" {
			t.Errorf("request %s %s, want the GitHub Enterprise GraphQL endpoint", r.Method, r.URL.Path)
		}
		requests++
		body, _ := io.ReadAll(r.Body)
		answer, err := answerGraphQL(body, func(owner, name, branch string) (string, bool) {
			sha, ok := heads[owner+"/"+name][branch]
			return sha, ok
		})
		if err != nil {
			t.Errorf("the fake cannot read the provider's request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		reply(w, http.StatusOK, answer)
	}))
	defer srv.Close()

	got := (&provider.GitHub{}).BranchHeads(context.Background(), srv.URL, "token", "bench", []provider.BranchQuery{
		{Repo: "bench/alpha", Branches: []string{"main"}},
		{Repo: "bench/beta", Branches: []string{"topic", "gone"}},
		{Repo: "bench/missing"},
	})
	if requests != 1 || len(got) != 3 {
		t.Fatalf("%d requests and %d answers, want one batch of three", requests, len(got))
	}
	if got[0].Err != nil || got[0].DefaultBranch != "main" || got[0].Heads["main"] != mainSHA {
		t.Errorf("alpha = %+v", got[0])
	}
	if got[1].Err != nil || got[1].Heads["topic"] != topicSHA || got[1].Heads["main"] != mainSHA {
		t.Errorf("beta = %+v", got[1])
	}
	if _, ok := got[1].Heads["gone"]; ok {
		t.Errorf("beta reports a branch the fake lacks: %+v", got[1])
	}
	if got[2].Err == nil || provider.ErrorClass(got[2].Err) != provider.ClassNotFound {
		t.Errorf("missing = %+v, want a not-found error", got[2])
	}
}
