package main

import (
	"context"

	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// graphReadTimeout bounds one page of the History graph (#548).
const graphReadTimeout = statusTimeout

// RepoGraphDTO is one page of a clone's History graph. A failed read keeps
// its rows empty and says why in Error and Problem, as RepoDetail does.
// Its fields are spelled out: the binding generator skips embedded structs.
type RepoGraphDTO struct {
	Rows     []git.GraphRow `json:"rows"`
	More     bool           `json:"more"`
	Capped   bool           `json:"capped,omitempty"`
	Branch   string         `json:"branch,omitempty"`
	Detached bool           `json:"detached,omitempty"`
	Upstream string         `json:"upstream,omitempty"`
	Error    string         `json:"error,omitempty"`
	Problem  *ProblemDTO    `json:"problem,omitempty"`
}

// GetRepoGraph reads the History graph's rows past the first skip commits.
// unsaved adds the unsaved changes row above HEAD on the first page: the
// window's status knows whether the clone has local changes.
func (a *sessionAPI) GetRepoGraph(sourceKey, repoKey string, skip int, unsaved bool) RepoGraphDTO {
	return a.be().GetRepoGraph(sourceKey, repoKey, skip, unsaved)
}

// getRepoGraphLocal is the local backend's GetRepoGraph. It only reads, so a
// read-only host serves it too.
func (s *localSession) getRepoGraphLocal(sourceKey, repoKey string, skip int, unsaved bool) RepoGraphDTO {
	s.mu.Lock()
	src, ok := s.cfg.Sources[sourceKey]
	repo, found := src.Repos[repoKey]
	if !ok || !found {
		s.mu.Unlock()
		return RepoGraphDTO{Rows: []git.GraphRow{}, Error: "tracked clone not found"}
	}
	path := status.RepoPath(s.cfg, sourceKey, repoKey, repo)
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(s.refreshContext(), graphReadTimeout)
	defer cancel()
	page, err := git.ReadGraph(ctx, path, skip, unsaved)
	if err != nil {
		return RepoGraphDTO{Rows: []git.GraphRow{}, Error: userMsg(err), Problem: problem(err)}
	}
	return RepoGraphDTO{Rows: page.Rows, More: page.More, Capped: page.Capped, Branch: page.Branch, Detached: page.Detached, Upstream: page.Upstream}
}
