package provider

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// FuzzBranchHeadsResponse feeds arbitrary GraphQL answers to both readers:
// they never panic, answer every query, and take only valid commit names
// of requested branches or the default branch.
func FuzzBranchHeadsResponse(f *testing.F) {
	oid := strings.Repeat("a1", 20)
	f.Add([]byte(`{"data":{"r0":{"defaultBranchRef":{"name":"main","target":{"oid":"` + oid + `"}},"b0":{"target":{"oid":"` + oid + `"}}},"r1":null},"errors":[{"type":"NOT_FOUND","path":["r1"]}]}`))
	f.Add([]byte(`{"data":{"r0":{"repository":{"rootRef":"main","h":{"sha":"` + oid + `"},"b0":{"sha":"` + oid + `"}}},"r1":{"repository":null}}}`))
	f.Add([]byte(`{"errors":[{"type":"RATE_LIMITED"}]}`))
	f.Add([]byte(`{"data":{"r0":[],"r1":"x"},"errors":[{"path":[1,2]},{"path":[]}]}`))
	branches := [][]string{{"dev"}, {"dev", "x"}}
	f.Fuzz(func(t *testing.T, body []byte) {
		var resp graphQLResponse
		if json.Unmarshal(body, &resp) != nil {
			return
		}
		for _, decode := range []func(json.RawMessage, []string) (BranchHeads, bool){decodeGitHubRepo, decodeGitLabProject} {
			out := make([]BranchHeads, len(branches))
			b := graphQLBatch{endpoint: "https://example.test/api/graphql", decode: decode}
			_ = b.read(resp, http.Header{}, branches, out)
			for i, h := range out {
				if h.Err == nil && h.Heads == nil {
					t.Fatalf("query %d has neither an answer nor an error", i)
				}
				for branch, commit := range h.Heads {
					if !objectID(commit) {
						t.Fatalf("head %q = %q", branch, commit)
					}
					requested := branch == h.DefaultBranch
					for _, want := range branches[i] {
						requested = requested || branch == want
					}
					if !requested {
						t.Fatalf("unrequested branch %q", branch)
					}
				}
			}
		}
	})
}
