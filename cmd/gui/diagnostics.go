//go:build !gitboxserver

package main

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/diag"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/pathkey"
)

func (a *App) PreviewDiagnostics() (string, error) {
	if !a.capabilities().Diagnostics {
		return "", errors.New("diagnostics.localOnly")
	}
	ctx, cancel := context.WithTimeout(a.localSession.refreshContext(), 2*time.Second)
	defer cancel()
	gitResult, err := git.Run(ctx, git.Request{Args: []string{"--version"}})
	var gitVersion string
	if err == nil {
		gitVersion = string(gitResult.Stdout)
	}

	now := time.Now()
	state := diag.State{
		AppVersion: version,
		Commit:     commit,
		GitVersion: gitVersion,
		Activity:   &a.diagnostics,
		StartupMS:  a.GetStartupTiming(),
	}
	for _, task := range a.GetScheduledTasks() {
		snapshot := diag.Task{Name: task.Name, InFlight: task.InFlight, LastResult: task.LastResult}
		if task.NextAt != 0 {
			next := max(0, task.NextAt-now.UnixMilli())
			snapshot.NextInMS = &next
		}
		state.Scheduler = append(state.Scheduler, snapshot)
	}
	document, err := a.localSession.collectDiagnostics(state, now).Document()
	a.diagnosticsMu.Lock()
	a.diagnosticsPreview = document
	a.diagnosticsMu.Unlock()
	return document, err
}

// ExportDiagnostics saves the preview already held by this window. New
// background activity cannot change the bytes while the user reviews them.
func (a *App) ExportDiagnostics(reviewed string) (bool, error) {
	if !a.capabilities().Diagnostics {
		return false, errors.New("diagnostics.localOnly")
	}
	a.diagnosticsMu.Lock()
	document := a.diagnosticsPreview
	a.diagnosticsMu.Unlock()
	if document == "" || document != reviewed {
		return false, errors.New("diagnostics.previewRequired")
	}
	path, err := a.saveDiagnosticsDialog()
	if err != nil {
		return false, errors.New("diagnostics.fileError")
	}
	if path == "" {
		return false, nil
	}
	cfgPath := a.localSession.getConfigPathLocal()
	if pathkey.Compare(path) == pathkey.Compare(cfgPath) {
		return false, errors.New("diagnostics.fileError")
	}
	if target, err := os.Stat(path); err == nil {
		if active, err := os.Stat(cfgPath); err == nil && os.SameFile(target, active) {
			return false, errors.New("diagnostics.fileError")
		}
	}
	if err := writeDiagnostics(path, document); err != nil {
		return false, errors.New("diagnostics.fileError")
	}
	return true, nil
}

func writeDiagnostics(path, document string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".gitbox-diagnostics-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := io.WriteString(f, document)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// collectDiagnostics builds the bundle of state and this session's config,
// with the last status of its clones and accounts. The config is read under
// s.mu, so the bundle never sees a config mid-edit; refreshMu comes first.
func (s *localSession) collectDiagnostics(state diag.State, now time.Time) diag.Bundle {
	s.refreshMu.Lock()
	rows := slices.Clone(s.cachedStatus)
	s.refreshMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	state.Config = s.cfg
	state.Credentials = maps.Clone(s.credentialStatus)
	for _, row := range rows {
		state.Clones = append(state.Clones, diag.CloneState{
			Source: row.Source, Repo: row.Repo, Path: row.Path, State: row.State,
			Ahead: row.Ahead, Behind: row.Behind, Modified: row.Modified, Untracked: row.Untracked, Conflicts: row.Conflicts,
			UpstreamGone: s.upstreamGone[row.Source+"/"+row.Repo],
		})
	}
	return diag.Collect(state, now)
}
