package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// GitLab implements Provider and RepoCreator
// for GitLab.com and self-hosted GitLab instances.
type GitLab struct{}

type gitlabProject struct {
	PathWithNS string `json:"path_with_namespace"`
	Desc       string `json:"description"`
	HTTPURL    string `json:"http_url_to_repo"`
	SSHURL     string `json:"ssh_url_to_repo"`
	Visibility string `json:"visibility"`
	Archived   bool   `json:"archived"`
	ForkedFrom *struct {
		ID int `json:"id"`
	} `json:"forked_from_project"`
}

func (g *GitLab) ListRepos(ctx context.Context, baseURL, token, username string) ([]RemoteRepo, error) {
	ctx, cancel := context.WithTimeout(ctx, listingTimeout)
	defer cancel()
	base := strings.TrimRight(baseURL, "/")
	headers := map[string]string{
		"PRIVATE-TOKEN": token,
	}

	var all []RemoteRepo
	page := 1
	for {
		url := fmt.Sprintf("%s/api/v4/projects?membership=true&per_page=100&page=%d", base, page)
		var batch []gitlabProject
		hdrs, err := doListGet(ctx, url, headers, &batch)
		if err != nil {
			return nil, fmt.Errorf("gitlab: %w", err)
		}
		if len(batch) == 0 {
			break
		}
		for _, p := range batch {
			all = append(all, RemoteRepo{
				FullName:    p.PathWithNS,
				Description: p.Desc,
				CloneHTTPS:  p.HTTPURL,
				CloneSSH:    p.SSHURL,
				Private:     p.Visibility != "public",
				Fork:        p.ForkedFrom != nil,
				Archived:    p.Archived,
			})
		}
		// GitLab uses x-next-page header; empty means last page.
		next := hdrs.Get("X-Next-Page")
		if next == "" || len(batch) < 100 {
			break
		}
		page++
	}
	return all, nil
}

// checkAuth reads the token's expiry on GitLab 15.5 and newer. Older
// instances and non-PAT credentials can still authenticate through /user.
func (g *GitLab) checkAuth(ctx context.Context, baseURL, token, _ string) (time.Time, error) {
	var self struct {
		ExpiresAt *string `json:"expires_at"`
	}
	apiBase := strings.TrimRight(baseURL, "/") + "/api/v4"
	headers := g.authHeaders(token)
	if _, err := doGet(ctx, apiBase+"/personal_access_tokens/self", headers, &self); err != nil {
		if !IsNotFound(err) && !IsUnauthorized(err) && !IsScopeDenied(err) {
			return time.Time{}, fmt.Errorf("gitlab: %w", err)
		}
		var user struct{}
		_, err := doGet(ctx, apiBase+"/user", headers, &user)
		if err != nil {
			return time.Time{}, fmt.Errorf("gitlab: %w", err)
		}
		return time.Time{}, nil
	}
	if self.ExpiresAt == nil {
		return time.Time{}, nil
	}
	// A date only: the token stops working on that day, UTC.
	expires, err := time.Parse("2006-01-02", *self.ExpiresAt)
	if err != nil {
		return time.Time{}, nil
	}
	return expires, nil
}

func (g *GitLab) authHeaders(token string) map[string]string {
	return map[string]string{
		"PRIVATE-TOKEN": token,
	}
}

// --- RepoCreator ---

func (g *GitLab) CreateRepo(ctx context.Context, baseURL, token, _, owner, repoName, description string, private bool) error {
	base := strings.TrimRight(baseURL, "/")
	apiURL := fmt.Sprintf("%s/api/v4/projects", base)
	visibility := "private"
	if !private {
		visibility = "public"
	}
	var body strings.Builder
	body.WriteString(fmt.Sprintf(`{"name":%q,"description":%q,"visibility":%q`, repoName, description, visibility))
	if owner != "" {
		// Resolve namespace ID for the group.
		nsURL := fmt.Sprintf("%s/api/v4/namespaces?search=%s", base, url.QueryEscape(owner))
		var namespaces []struct {
			ID       int64  `json:"id"`
			FullPath string `json:"full_path"`
		}
		if _, err := doListGet(ctx, nsURL, g.authHeaders(token), &namespaces); err == nil {
			for _, ns := range namespaces {
				if strings.EqualFold(ns.FullPath, owner) {
					body.WriteString(fmt.Sprintf(`,"namespace_id":%d`, ns.ID))
					break
				}
			}
		}
	}
	body.WriteString("}")
	_, err := doPost(ctx, apiURL, g.authHeaders(token), strings.NewReader(body.String()), nil)
	if err != nil {
		return fmt.Errorf("gitlab create repo: %w", err)
	}
	return nil
}

// --- OrgLister ---

func (g *GitLab) ListUserOrgs(ctx context.Context, baseURL, token, _ string) (OrgList, error) {
	base := strings.TrimRight(baseURL, "/")
	// min_access_level=30 = Developer or higher (can create projects).
	apiURL := fmt.Sprintf("%s/api/v4/groups?min_access_level=30&per_page=100", base)
	type group struct {
		FullPath string `json:"full_path"`
	}
	groups, complete, err := listNumberedPages[group](ctx, apiURL, g.authHeaders(token), 10, gitLabNextPage)
	if err != nil {
		return OrgList{}, fmt.Errorf("gitlab list groups: %w", err)
	}
	result := OrgList{Names: make([]string, len(groups)), Complete: complete}
	for i, group := range groups {
		result.Names[i] = group.FullPath
	}
	return result, nil
}

func gitLabNextPage(headers http.Header, _ int, current int) int {
	if next := headers.Get("X-Next-Page"); next != "" {
		page, err := strconv.Atoi(next)
		if err != nil || page <= current {
			return -1
		}
		return page
	}
	if hasNextPage(headers) {
		return current + 1
	}
	return 0
}

func (g *GitLab) RepoExists(ctx context.Context, baseURL, token, _, owner, repoName string) (bool, error) {
	base := strings.TrimRight(baseURL, "/")
	// GitLab uses URL-encoded "owner/repo" as the project ID.
	encoded := url.PathEscape(owner + "/" + repoName)
	apiURL := fmt.Sprintf("%s/api/v4/projects/%s", base, encoded)
	var proj gitlabProject
	if _, err := doGet(ctx, apiURL, g.authHeaders(token), &proj); err != nil {
		if IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("gitlab repo exists: %w", err)
	}
	return true, nil
}

// --- PRLister ---

type gitlabMR struct {
	IID       int    `json:"iid"`
	Title     string `json:"title"`
	WebURL    string `json:"web_url"`
	UpdatedAt string `json:"updated_at"`
	Draft     bool   `json:"draft"`
	Author    struct {
		Username string `json:"username"`
	} `json:"author"`
	References struct {
		Full string `json:"full"` // "group/proj!123"
	} `json:"references"`
}

// ListAccountPRs implements PRLister for GitLab using the `merge_requests` API.
// Two scoped calls: authored (`scope=created_by_me`) and reviewer-requested.
func (g *GitLab) ListAccountPRs(ctx context.Context, baseURL, token, username string, includeDrafts bool) (AccountPRs, error) {
	if username == "" {
		return AccountPRs{}, fmt.Errorf("gitlab list prs: empty username")
	}
	base := strings.TrimRight(baseURL, "/")
	headers := g.authHeaders(token)

	result := AccountPRs{ByRepo: map[string]PRSummary{}}

	authoredURL := fmt.Sprintf("%s/api/v4/merge_requests?scope=created_by_me&state=opened&per_page=100", base)
	authored, authoredComplete, err := g.listMRs(ctx, authoredURL, headers, includeDrafts)
	if err != nil {
		return AccountPRs{}, fmt.Errorf("gitlab authored MRs: %w", err)
	}
	for _, pr := range authored {
		sum := result.ByRepo[pr.RepoFull]
		sum.Authored = append(sum.Authored, pr)
		result.ByRepo[pr.RepoFull] = sum
	}

	reviewerURL := fmt.Sprintf("%s/api/v4/merge_requests?scope=all&state=opened&reviewer_username=%s&per_page=100",
		base, url.QueryEscape(username))
	reviewer, reviewerComplete, err := g.listMRs(ctx, reviewerURL, headers, true) // reviewer list ignores draft filter
	if err != nil {
		return AccountPRs{}, fmt.Errorf("gitlab reviewer MRs: %w", err)
	}
	for _, pr := range reviewer {
		if pr.IsDraft {
			continue
		}
		sum := result.ByRepo[pr.RepoFull]
		sum.ReviewRequested = append(sum.ReviewRequested, pr)
		result.ByRepo[pr.RepoFull] = sum
	}

	result.Complete = authoredComplete && reviewerComplete
	return result, nil
}

func (g *GitLab) listMRs(ctx context.Context, reqURL string, headers map[string]string, includeDrafts bool) ([]PullRequest, bool, error) {
	mrs, complete, err := listNumberedPages[gitlabMR](ctx, reqURL, headers, 10, gitLabNextPage)
	if err != nil {
		return nil, false, err
	}
	out := make([]PullRequest, 0, len(mrs))
	for _, mr := range mrs {
		if mr.Draft && !includeDrafts {
			continue
		}
		full := mr.References.Full
		if idx := strings.Index(full, "!"); idx > 0 {
			full = full[:idx]
		}
		pr := PullRequest{
			Number:   mr.IID,
			Title:    mr.Title,
			URL:      mr.WebURL,
			Author:   mr.Author.Username,
			IsDraft:  mr.Draft,
			RepoFull: full,
		}
		if t, err := time.Parse(time.RFC3339, mr.UpdatedAt); err == nil {
			pr.Updated = t
		}
		out = append(out, pr)
	}
	return out, complete, nil
}
