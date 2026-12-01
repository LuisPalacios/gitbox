// Package provider defines the interface and implementations for Git hosting provider APIs.
package provider

import (
	"context"
	"fmt"
	"time"
)

// RemoteRepo is the normalized representation of a repository returned by any provider.
type RemoteRepo struct {
	FullName    string `json:"full_name"` // "org/repo" format
	Description string `json:"description"`
	CloneHTTPS  string `json:"clone_https"`
	CloneSSH    string `json:"clone_ssh"`
	Private     bool   `json:"private"`
	Fork        bool   `json:"fork"`
	Archived    bool   `json:"archived"`
}

// Provider can list repositories visible to an authenticated user.
type Provider interface {
	// ListRepos returns every repo visible to the authenticated user,
	// handling pagination internally.
	ListRepos(ctx context.Context, baseURL, token, username string) ([]RemoteRepo, error)
}

// RepoCreator can create repositories on a provider and check existence.
// Implemented by GitHub, GitLab, Gitea, and Forgejo.
// The username parameter is required for Gitea/Forgejo auth probing (PAT vs Basic).
// If owner is empty, the repo is created under the authenticated user's personal namespace.
// If owner is non-empty, the repo is created under that organization/group.
type RepoCreator interface {
	CreateRepo(ctx context.Context, baseURL, token, username, owner, repoName, description string, private bool) error
	RepoExists(ctx context.Context, baseURL, token, username, owner, repoName string) (bool, error)
}

// OrgLister can list organizations/groups the authenticated user belongs to.
type OrgLister interface {
	ListUserOrgs(ctx context.Context, baseURL, token, username string) (OrgList, error)
}

// OrgList contains the names found and whether the provider returned all pages.
type OrgList struct {
	Names    []string
	Complete bool
}

// PullRequest is a normalized representation of an open PR / merge request.
type PullRequest struct {
	Number   int       `json:"number"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	Author   string    `json:"author"`
	Updated  time.Time `json:"updated"`
	IsDraft  bool      `json:"isDraft"`
	RepoFull string    `json:"repoFull"` // "owner/repo"
}

// PRSummary partitions PRs by the authenticated user's role.
type PRSummary struct {
	Authored        []PullRequest `json:"authored"`
	ReviewRequested []PullRequest `json:"reviewRequested"`
}

// AccountPRs is the current PR picture for one authenticated account,
// keyed by repo full name ("owner/repo", case as reported by the API).
type AccountPRs struct {
	ByRepo   map[string]PRSummary `json:"byRepo"`
	Complete bool                 `json:"complete"`
}

// PRLister can list open PRs authored by, or requesting review from,
// the authenticated user. Implemented opt-in per provider.
type PRLister interface {
	ListAccountPRs(ctx context.Context, baseURL, token, username string, includeDrafts bool) (AccountPRs, error)
}

// CheckAuth makes a minimal authenticated API call to verify the
// credentials work, and returns when the token expires, or the zero time when
// the provider doesn't say (Gitea, Forgejo and Bitbucket never do; tokens
// without an expiry neither).
func CheckAuth(ctx context.Context, providerName, baseURL, token, username string) (time.Time, error) {
	prov, err := byName(providerName)
	if err != nil {
		return time.Time{}, err
	}
	expires, err := prov.checkAuth(ctx, baseURL, token, username)
	if err != nil {
		return time.Time{}, err
	}
	// The token just worked, so an expiry in the past is bogus data (GitHub
	// briefly sent the request time in this header).
	if !expires.After(time.Now()) {
		return time.Time{}, nil
	}
	return expires, nil
}

// ByName returns the Provider implementation for a given provider name.
func ByName(name string) (Provider, error) {
	return byName(name)
}

type credentialProvider interface {
	Provider
	checkAuth(ctx context.Context, baseURL, token, username string) (time.Time, error)
}

func byName(name string) (credentialProvider, error) {
	switch name {
	case "github":
		return &GitHub{}, nil
	case "gitea", "forgejo":
		return &Gitea{}, nil
	case "gitlab":
		return &GitLab{}, nil
	case "bitbucket":
		return &Bitbucket{}, nil
	default:
		return nil, fmt.Errorf("provider %q does not support repository discovery", name)
	}
}
