package main

import (
	"context"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/identity"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// The author of a version, as the History detail compares it with the
// identity the clone saves versions under (#574).
const (
	authorMatch    = "match"    // the clone's identity
	authorMismatch = "mismatch" // the owner's name with another email
	authorOther    = "other"    // another person
)

// CommitDetailDTO is one version of a clone, as the History detail shows
// it. A failed read leaves Detail nil and says why in Error and Problem.
type CommitDetailDTO struct {
	Detail *git.CommitDetail `json:"detail,omitempty"`
	// Identity compares the author with the clone's identity: match,
	// mismatch or other; empty when the clone has no email to compare.
	Identity      string `json:"identity,omitempty"`
	ExpectedName  string `json:"expectedName,omitempty"`
	ExpectedEmail string `json:"expectedEmail,omitempty"`
	// WebURL is the version's page on the provider, set only when a
	// remote-tracking branch holds the version.
	WebURL string `json:"webURL,omitempty"`
	// Provider names the account's provider, for "View on <provider>".
	Provider string      `json:"provider,omitempty"`
	Error    string      `json:"error,omitempty"`
	Problem  *ProblemDTO `json:"problem,omitempty"`
}

// GetCommitDetail reads one version of a clone for the History detail.
func (a *sessionAPI) GetCommitDetail(sourceKey, repoKey, hash string) CommitDetailDTO {
	return a.be().GetCommitDetail(sourceKey, repoKey, hash)
}

// getCommitDetailLocal is the local backend's GetCommitDetail. It only
// reads, so a read-only host serves it too.
func (s *localSession) getCommitDetailLocal(sourceKey, repoKey, hash string) CommitDetailDTO {
	s.mu.Lock()
	src, ok := s.cfg.Sources[sourceKey]
	repo, found := src.Repos[repoKey]
	if !ok || !found {
		s.mu.Unlock()
		return CommitDetailDTO{Error: "tracked clone not found"}
	}
	path := status.RepoPath(s.cfg, sourceKey, repoKey, repo)
	acct := s.cfg.Accounts[src.Account]
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(s.refreshContext(), graphReadTimeout)
	defer cancel()
	d, err := git.ReadCommitDetail(ctx, path, hash)
	if err != nil {
		return CommitDetailDTO{Error: userMsg(err), Problem: problem(err)}
	}
	name, email := identity.ResolveIdentity(repo, acct)
	dto := CommitDetailDTO{Detail: &d, Identity: compareAuthor(d.Author, name, email), ExpectedName: name, ExpectedEmail: email}
	if d.Remote && acct.URL != "" {
		dto.WebURL = git.CommitWebURL(acct.Provider, git.RepoWebURL(acct.URL, repoKey), d.Hash)
		dto.Provider = acct.Provider
	}
	return dto
}

// compareAuthor says whether a version's author is the clone's identity,
// the same person under another email, or someone else. The email decides;
// the name only tells the owner's other email from another person.
func compareAuthor(author git.CommitPerson, name, email string) string {
	if strings.TrimSpace(email) == "" {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(author.Email), strings.TrimSpace(email)) {
		return authorMatch
	}
	if n := strings.TrimSpace(name); n != "" && strings.EqualFold(strings.TrimSpace(author.Name), n) {
		return authorMismatch
	}
	return authorOther
}
