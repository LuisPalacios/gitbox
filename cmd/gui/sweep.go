package main

import (
	"crypto/rand"
	"os"
	"slices"

	"github.com/LuisPalacios/gitbox/pkg/git"
)

// pendingSweep binds one displayed selection to the clone and tips that
// produced it. A new preview or a server reconnect expires the selection.
type pendingSweep struct {
	source, repo, id string
	folder           os.FileInfo
	result           git.SweepResult
}

// SweepPreviewDTO holds the read-only preview of stale branches.
type SweepPreviewDTO struct {
	ID       string   `json:"id"`
	Merged   []string `json:"merged"`
	Gone     []string `json:"gone"`
	Squashed []string `json:"squashed"`
	Error    string   `json:"error,omitempty"`
}

// SweepDeleteDTO holds the result of actually deleting branches.
type SweepDeleteDTO struct {
	Skipped []string `json:"skipped"`
	Deleted []string `json:"deleted"`
	Error   string   `json:"error,omitempty"`
}

// PreviewSweep scans for stale branches without deleting anything.
func (a *sessionAPI) PreviewSweep(sourceKey, repoKey string) SweepPreviewDTO {
	return a.be().PreviewSweep(sourceKey, repoKey)
}

// previewSweepLocal is the local backend's PreviewSweep.
func (s *localSession) previewSweepLocal(sourceKey, repoKey string) SweepPreviewDTO {
	// Expire the previous request before scanning, even if this one fails.
	request := &pendingSweep{source: sourceKey, repo: repoKey}
	s.mu.Lock()
	s.sweepPreview = request
	s.mu.Unlock()
	path, err := s.resolveRepoPath(sourceKey, repoKey)
	if err != nil {
		return SweepPreviewDTO{Error: userMsg(err)}
	}
	folder, err := os.Stat(path)
	if err != nil {
		return SweepPreviewDTO{Error: userMsg(err)}
	}
	result, err := git.SweepBranches(path)
	if err != nil {
		return SweepPreviewDTO{Error: userMsg(err)}
	}
	preview := SweepPreviewDTO{Merged: slices.Clone(result.Merged), Gone: slices.Clone(result.Gone), Squashed: slices.Clone(result.Squashed)}
	if len(result.Merged) > 0 {
		s.mu.Lock()
		if s.sweepPreview == request {
			preview.ID = rand.Text()
			request.id, request.result, request.folder = preview.ID, result, folder
		}
		s.mu.Unlock()
	}
	return preview
}

// ConfirmSweep deletes the merged branches found by PreviewSweep.
func (a *sessionAPI) ConfirmSweep(sourceKey, repoKey string, selection SweepPreviewDTO) SweepDeleteDTO {
	return a.be().ConfirmSweep(sourceKey, repoKey, selection)
}

// confirmSweepLocal is the local backend's ConfirmSweep.
func (s *localSession) confirmSweepLocal(sourceKey, repoKey string, selection SweepPreviewDTO) SweepDeleteDTO {
	path, err := s.resolveRepoPath(sourceKey, repoKey)
	if err != nil {
		return SweepDeleteDTO{Error: userMsg(err)}
	}
	folder, err := os.Stat(path)
	if err != nil {
		return SweepDeleteDTO{Error: userMsg(err)}
	}
	s.mu.Lock()
	pending := s.sweepPreview
	if selection.ID == "" || pending == nil || pending.id != selection.ID || pending.source != sourceKey || pending.repo != repoKey || !os.SameFile(pending.folder, folder) ||
		!slices.Equal(pending.result.Gone, selection.Gone) || !slices.Equal(pending.result.Merged, selection.Merged) || !slices.Equal(pending.result.Squashed, selection.Squashed) {
		s.mu.Unlock()
		return SweepDeleteDTO{Skipped: slices.Clone(selection.Merged)}
	}
	s.sweepPreview = nil
	s.mu.Unlock()
	// Gone and squashed branches are informational only.
	result := pending.result
	result.Gone, result.Squashed = nil, nil
	deleted, skipped, errs := git.DeletePreviewedBranches(path, result)
	response := SweepDeleteDTO{Deleted: deleted, Skipped: skipped}
	if len(errs) > 0 {
		response.Error = userMsg(errs[0])
	}
	return response
}
