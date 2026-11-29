package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

// The status of the local session between launches (#360). When the
// session closes, it writes the last status it showed to a file next to
// gitbox.json. The next cold start reuses it under rule D4 of #353: the
// snapshot is fresh when it is younger than the session's periodic sync
// interval (statusFreshnessOff when periodic sync is off) and was taken
// for the same config revision, the domain hash of the file. A fresh
// snapshot shows at once while the session reads every working tree again,
// and the first fetch cycle after it fetches only the clones whose last
// fetch is older than the window. Nothing else is trusted: credentials,
// mirrors and PR lists are checked as on any launch.
//
// The file holds what the window showed and no secret: no error text, no
// problem detail, no URL and nothing a provider returned. A row that ended
// in an error is left out; the new sweep shows it again.

const (
	statusSnapshotName    = "status-snapshot.json"
	statusSnapshotVersion = 1
	// statusFreshnessOff is the freshness window when periodic sync is off.
	statusFreshnessOff = 15 * time.Minute
)

type statusSnapshot struct {
	Version int       `json:"version"`
	SavedAt time.Time `json:"savedAt"`
	// Domain is the hex of the config file's domain hash when it was taken.
	Domain string        `json:"domain"`
	Rows   []snapshotRow `json:"rows"`
}

// snapshotRow is one row as the window showed it, with the network checks
// it rests on.
type snapshotRow struct {
	Source    string `json:"source"`
	Repo      string `json:"repo"`
	Account   string `json:"account"`
	Path      string `json:"path"`
	State     string `json:"state"`
	Ahead     int    `json:"ahead"`
	Behind    int    `json:"behind"`
	Modified  int    `json:"modified"`
	Untracked int    `json:"untracked"`
	Conflicts int    `json:"conflicts"`
	Branch    string `json:"branch,omitempty"`
	IsDefault *bool  `json:"isDefault,omitempty"`
	CheckedAt string `json:"checkedAt,omitempty"`
	// RefsAt is the last fetch that succeeded, ExistenceAt the last check
	// that the upstream exists or is gone, and Gone that it is gone.
	RefsAt      time.Time `json:"refsAt,omitzero"`
	ExistenceAt time.Time `json:"existenceAt,omitzero"`
	Gone        bool      `json:"gone,omitempty"`
}

// statusResume is a fresh snapshot the session started from. Guarded by mu.
type statusResume struct {
	savedAt time.Time
	// rows are shown at once by the first dashboard load; a completed
	// status sweep drops them.
	rows []StatusResult
	// trusted are the clones whose last fetch is inside the window; the
	// first fetch cycle skips them, and consumed marks that it ran.
	trusted  map[statusRepoKey]bool
	consumed bool
}

// StatusResumeDTO is the local session's status from its last run (#360),
// shown at once on a cold start while the session reads it again.
type StatusResumeDTO struct {
	SavedAt string         `json:"savedAt"`
	Rows    []StatusResult `json:"rows"`
}

// snapshotFresh is rule D4: a snapshot taken for the config domain current
// is fresh at now while it is younger than window.
func snapshotFresh(snap statusSnapshot, current string, now time.Time, window time.Duration) bool {
	return snap.Version == statusSnapshotVersion && snap.Domain != "" && snap.Domain == current && withinWindow(snap.SavedAt, now, window)
}

// withinWindow reports whether at happened less than window before now. A
// time in the future (a clock set back) is not.
func withinWindow(at, now time.Time, window time.Duration) bool {
	age := now.Sub(at)
	return !at.IsZero() && age >= 0 && age < window
}

// statusFreshness is the window of a periodic_sync value.
func statusFreshness(periodicSync string) time.Duration {
	if every, ok := fleetInterval(periodicSync); ok && every > 0 {
		return every
	}
	return statusFreshnessOff
}

func statusSnapshotPath(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), statusSnapshotName)
}

func domainKey(rev config.FileRevision) string {
	h := rev.Domain()
	if h.IsZero() {
		return ""
	}
	return hex.EncodeToString(h[:])
}

// knownStates are the states a snapshot row may carry.
var knownStates = func() map[string]bool {
	states := map[string]bool{}
	for s := status.Clean; s <= status.RootOffline; s++ {
		if s != status.Error {
			states[s.String()] = true
		}
	}
	return states
}()

// saveStatusSnapshot writes the status the session shows, when it has one
// for its current config. A session that keeps no status between launches
// (statusFreshnessWindow nil) writes nothing.
func (s *localSession) saveStatusSnapshot() {
	if s.statusFreshnessWindow == nil {
		return
	}
	current := s.snapshotRefreshConfig()
	s.refreshMu.Lock()
	rows, cfg := s.cachedStatus, s.cachedStatusConfig
	s.refreshMu.Unlock()
	if cfg == nil || !reflect.DeepEqual(cfg, current) {
		return
	}
	shown := s.overlayStatus(rows)
	s.mu.Lock()
	if !s.cfgLoaded || s.cfgPath == "" {
		s.mu.Unlock()
		return
	}
	snap := statusSnapshot{Version: statusSnapshotVersion, SavedAt: time.Now().UTC(), Domain: domainKey(s.cfgBase), Rows: []snapshotRow{}}
	for _, row := range shown {
		if !knownStates[row.State] {
			continue
		}
		key := statusRepoKey{row.Source, row.Repo}
		out := snapshotRow{Source: row.Source, Repo: row.Repo, Account: row.Account, Path: row.Path, State: row.State,
			Ahead: row.Ahead, Behind: row.Behind, Modified: row.Modified, Untracked: row.Untracked, Conflicts: row.Conflicts,
			Branch: row.Branch, IsDefault: row.IsDefault, CheckedAt: row.CheckedAt, Gone: s.upstreamGone[row.Source+"/"+row.Repo]}
		if check := s.statusNetwork[key]; check.identity.path == row.Path && check.identity.account == row.Account {
			out.RefsAt, out.ExistenceAt = check.refs.UTC(), check.existence.UTC()
		}
		snap.Rows = append(snap.Rows, out)
	}
	path := statusSnapshotPath(s.cfgPath)
	s.mu.Unlock()
	if snap.Domain == "" {
		return
	}
	if err := writeStatusSnapshot(path, snap); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not keep the status for the next launch: %s\n", userMsg(err))
	}
}

// writeStatusSnapshot replaces the file in one step, readable by its owner
// only.
func writeStatusSnapshot(path string, snap statusSnapshot) error {
	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), statusSnapshotName+".*")
	if err != nil {
		return err
	}
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Chmod(0o600), tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

// loadStatusSnapshot starts the session from the snapshot of its last run
// when it is fresh: the rows to show at once, the network checks they rest
// on, and the clones the first fetch cycle may skip. A row whose clone the
// config no longer describes the same way is left out. The caller loaded
// the config; nothing else runs on the session yet.
func (s *localSession) loadStatusSnapshot() {
	s.mu.Lock()
	s.resume = nil
	loaded, path, current := s.cfgLoaded, statusSnapshotPath(s.cfgPath), domainKey(s.cfgBase)
	s.mu.Unlock()
	if s.statusFreshnessWindow == nil || !loaded {
		return
	}
	window := s.statusFreshnessWindow()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var snap statusSnapshot
	if json.Unmarshal(data, &snap) != nil {
		return
	}
	now := time.Now()
	if !snapshotFresh(snap, current, now, window) {
		return
	}
	resume := &statusResume{savedAt: snap.SavedAt, rows: []StatusResult{}, trusted: map[statusRepoKey]bool{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if domainKey(s.cfgBase) != current {
		return // the config changed meanwhile
	}
	for _, row := range snap.Rows {
		key := statusRepoKey{row.Source, row.Repo}
		identity, ok := statusRepoIdentity(s.cfg, key)
		if !ok || identity.path != row.Path || identity.account != row.Account || !knownStates[row.State] {
			continue
		}
		resume.rows = append(resume.rows, StatusResult{Source: row.Source, Repo: row.Repo, Account: row.Account, Path: row.Path, State: row.State,
			Ahead: row.Ahead, Behind: row.Behind, Modified: row.Modified, Untracked: row.Untracked, Conflicts: row.Conflicts,
			Branch: row.Branch, IsDefault: row.IsDefault, CheckedAt: row.CheckedAt})
		check := s.networkChecksFor(key, identity)
		if row.RefsAt.After(check.refs) {
			check.refs = row.RefsAt
		}
		if row.ExistenceAt.After(check.existence) {
			check.existence = row.ExistenceAt
		}
		s.statusNetwork[key] = check
		at := row.RefsAt
		if row.Gone {
			at = row.ExistenceAt
			if s.upstreamGone == nil {
				s.upstreamGone = make(map[string]bool)
			}
			s.upstreamGone[row.Source+"/"+row.Repo] = true
		}
		if withinWindow(at, now, window) {
			resume.trusted[key] = true
		}
	}
	s.resume = resume
}

// statusResumeDTO is what GetStartupSnapshot shows of the resumed status:
// the saved rows until the first sweep of this run completes. Caller holds
// mu.
func (s *localSession) statusResumeDTO() *StatusResumeDTO {
	if s.resume == nil || s.resume.rows == nil {
		return nil
	}
	return &StatusResumeDTO{SavedAt: s.resume.savedAt.UTC().Format(time.RFC3339), Rows: append([]StatusResult{}, s.resume.rows...)}
}

// dropResumeRows forgets the saved rows once the session has its own.
func (s *localSession) dropResumeRows() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resume != nil {
		s.resume.rows = nil
	}
}

// takeResumeTrust hands the first fetch cycle after a fresh snapshot the
// clones it may skip. Every later cycle, and every cycle without a fresh
// snapshot, gets ok false and fetches every clone.
func (s *localSession) takeResumeTrust() (trusted map[statusRepoKey]bool, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resume == nil || s.resume.consumed {
		return nil, false
	}
	s.resume.consumed = true
	return s.resume.trusted, true
}
