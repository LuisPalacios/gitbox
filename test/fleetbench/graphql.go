package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// The fake's GitHub GraphQL answer to provider.GitHub.BranchHeads (#435):
// the batched branch heads the quick check asks for. It reads only the
// variables pkg/provider sends, o<i> and n<i> for repository i and
// q<i>_<j> for its branch j, and answers in the shape that provider's
// decoder reads. TestGraphQLFakeMatchesTheProvider fails when the
// provider's request drifts from it.

// graphQLVar names one variable of the batch.
var graphQLVar = regexp.MustCompile(`^(o|n)(\d+)$|^q(\d+)_(\d+)$`)

// headLookup resolves a branch of a repository: its commit, and whether
// both exist.
type headLookup func(owner, name, branch string) (string, bool)

// answerGraphQL answers one batch request body. Every repository it can
// read gets its default branch, main, and the branches it was asked for;
// one it cannot find is null with a NOT_FOUND error, as GitHub answers.
func answerGraphQL(body []byte, head headLookup) (any, error) {
	var req struct {
		Query     string            `json:"query"`
		Variables map[string]string `json:"variables"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(req.Query, "query") {
		return nil, fmt.Errorf("not a query")
	}
	type repo struct {
		owner, name string
		branches    map[string]string // alias index -> branch
	}
	repos := map[string]*repo{}
	get := func(i string) *repo {
		if repos[i] == nil {
			repos[i] = &repo{branches: map[string]string{}}
		}
		return repos[i]
	}
	for name, value := range req.Variables {
		m := graphQLVar.FindStringSubmatch(name)
		switch {
		case m == nil:
			return nil, fmt.Errorf("unknown variable %q", name)
		case m[1] == "o":
			get(m[2]).owner = value
		case m[1] == "n":
			get(m[2]).name = value
		default:
			branch, ok := strings.CutPrefix(value, "refs/heads/")
			if !ok {
				return nil, fmt.Errorf("variable %q is not a branch ref", name)
			}
			get(m[3]).branches[m[4]] = branch
		}
	}
	data := map[string]any{}
	var issues []any
	for i, r := range repos {
		alias := "r" + i
		if r.owner == "" || r.name == "" || !strings.Contains(req.Query, alias+":repository(") {
			return nil, fmt.Errorf("repository %s is not asked for as the provider does", alias)
		}
		sha, ok := head(r.owner, r.name, "main")
		if !ok {
			data[alias] = nil
			issues = append(issues, map[string]any{"type": "NOT_FOUND", "path": []string{alias}, "message": "Could not resolve to a Repository"})
			continue
		}
		fields := map[string]any{"defaultBranchRef": map[string]any{"name": "main", "target": map[string]string{"oid": sha}}}
		for j, branch := range r.branches {
			if got, found := head(r.owner, r.name, branch); found {
				fields["b"+j] = map[string]any{"target": map[string]string{"oid": got}}
			} else {
				fields["b"+j] = nil
			}
		}
		data[alias] = fields
	}
	out := map[string]any{"data": data}
	if len(issues) > 0 {
		out["errors"] = issues
	}
	return out, nil
}
