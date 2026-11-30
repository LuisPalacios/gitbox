package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/freshness"
)

// The freshness settings of a session and the window's away signal (#436).
//
// A window resolves each session's choices with ClientPrefs.FreshnessFor
// (syncTaskInterval) and gives them to the session: the local one takes
// them here, a remote one sends them to its host with SetFreshness, where
// the host's session takes them the same way. The planner's tiers and the
// idle sweep read them from the session (localSession.freshness).
//
// Away is apart from the process lifetimes (daemonIdle,
// remotesIdleTimeout, --idle): it says whether anybody is using gitbox. A
// session is away when no viewer is attached or every attached viewer said
// it is away. The window is the local session's viewer; on a host, each
// connected client is one.

// windowViewer is the viewer id of a window process's own window.
const windowViewer = "window"

// sessionFreshness holds what a session's freshness choices resolved to.
type sessionFreshness struct {
	mu  sync.Mutex
	set bool
	f   config.Freshness
	// persist, set on a host's daemon, keeps the last accepted choices
	// across a restart.
	persist func(config.FreshnessPrefs)
}

// defaultFreshness is what a session uses before it is told anything: the
// choices of a configuration without freshness keys.
func defaultFreshness() config.Freshness {
	return (&config.ClientPrefs{}).FreshnessFor("")
}

// freshness is the session's freshness: its interval, tiers and choices.
func (s *localSession) freshness() config.Freshness {
	s.fresh.mu.Lock()
	defer s.fresh.mu.Unlock()
	if !s.fresh.set {
		return defaultFreshness()
	}
	return s.fresh.f
}

// freshnessSettings are the tiers the session's planner applies.
func (s *localSession) freshnessSettings() freshness.Settings { return s.freshness().Settings }

// setFreshness installs f: the planner's tiers, the idle sweep and the
// interval of the session's own fleet checks. A daemon keeps the choices
// under the same lock, so its file always matches what it runs, and writes
// it only when they changed.
func (s *localSession) setFreshness(f config.Freshness) {
	s.fresh.mu.Lock()
	changed := !s.fresh.set || s.fresh.f.Choices != f.Choices
	s.fresh.f, s.fresh.set = f, true
	s.sessionTasks.setFleetInterval(f.Interval)
	if changed && s.fresh.persist != nil {
		s.fresh.persist(f.Choices)
	}
	s.fresh.mu.Unlock()
	s.kickSweep()
}

// testFleetInterval, set only in the e2e_sentinel build of the server,
// accepts the short intervals the sshd tests need (#247).
var testFleetInterval func(string) (time.Duration, bool)

// resolveHostFreshness checks the choices a window sent with the same
// Resolve the window uses. Only the e2e build of the server also takes an
// interval no window offers.
func resolveHostFreshness(prefs config.FreshnessPrefs) (config.Freshness, error) {
	if testFleetInterval != nil {
		if every, ok := testFleetInterval(prefs.PeriodicSync); ok {
			offered := prefs
			offered.PeriodicSync = config.DefaultPeriodicSync
			f, err := offered.Resolve()
			f.Choices, f.Interval = prefs, every
			return f, err
		}
	}
	return prefs.Resolve()
}

// SetFreshness gives the host's session the freshness settings of the
// window it serves. It refuses any value Settings does not offer.
func (b localBackend) SetFreshness(prefs config.FreshnessPrefs) error {
	f, err := resolveHostFreshness(prefs)
	if err != nil {
		return err
	}
	b.s.setFreshness(f)
	return nil
}

// SetClientAway records whether the window of the client clientID is in
// use. A client that is not attached changes nothing.
func (b localBackend) SetClientAway(clientID string, away bool) error {
	if !clientIDRE.MatchString(clientID) {
		return errors.New("invalid client id")
	}
	b.s.reportViewer(clientID, away)
	return nil
}

func (r *RemoteBackend) SetFreshness(prefs config.FreshnessPrefs) error {
	return r.callErr("SetFreshness", prefs)
}

func (r *RemoteBackend) SetClientAway(clientID string, away bool) error {
	return r.callErr("SetClientAway", clientID, away)
}

// awayTracker is who looks at a session and whether each is away.
type awayTracker struct {
	mu       sync.Mutex
	attached map[string]int
	away     map[string]bool
}

// attachViewer adds the viewer id to the session until the returned detach
// runs, and lets the idle sweep follow.
func (s *localSession) attachViewer(id string) (detach func()) {
	done := s.viewers.attach(id)
	s.kickSweep()
	return func() {
		done()
		s.kickSweep()
	}
}

// reportViewer records whether the viewer id is away, and lets the idle
// sweep follow.
func (s *localSession) reportViewer(id string, away bool) {
	if s.viewers.report(id, away) {
		s.kickSweep()
	}
}

// attach adds a viewer. A viewer that attaches is active until it says
// otherwise: connecting counts as activity. detach takes it out again.
func (t *awayTracker) attach(id string) (detach func()) {
	t.mu.Lock()
	if t.attached == nil {
		t.attached, t.away = map[string]int{}, map[string]bool{}
	}
	t.attached[id]++
	delete(t.away, id)
	t.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if t.attached[id]--; t.attached[id] <= 0 {
				delete(t.attached, id)
				delete(t.away, id)
			}
		})
	}
}

// report records whether the attached viewer id is away and reports a
// change.
func (t *awayTracker) report(id string, away bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.attached[id] == 0 || t.away[id] == away {
		return false
	}
	t.away[id] = away
	return true
}

// isAway reports whether nobody uses the session: no viewer is attached,
// or every attached viewer is away.
func (t *awayTracker) isAway() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.attached {
		if !t.away[id] {
			return false
		}
	}
	return true
}

// ─── The window's bindings ─────────────────────────────────────

// SetWindowAway records whether the window is out of use: hidden,
// unfocused or without input for a while (Window.svelte, lib/away.ts). The
// shell tells every session it holds; a remote session tells its host. at
// is when the window saw the state, strictly increasing across reports and
// reloads (performance.timeOrigin + performance.now()): binding calls may
// run in any order, and a report older than the last one changes nothing.
// The terminals and Remote hosts windows run no worker (shell.go), so they
// tell no session: their local session must never sweep.
func (a *App) SetWindowAway(away bool, at float64) {
	if a.windowMode == "terminals" || a.windowMode == "remotes" {
		return
	}
	sessions := a.sessions() // built outside the lock: a remote session reads the state when it opens
	a.windowAwayMu.Lock()
	defer a.windowAwayMu.Unlock()
	if at <= a.windowAwayAt {
		return
	}
	a.windowAway, a.windowAwayAt = away, at
	for _, s := range sessions.list() {
		s.setAway(away)
	}
}

// isWindowAway reports the window's last state.
func (a *App) isWindowAway() bool {
	a.windowAwayMu.Lock()
	defer a.windowAwayMu.Unlock()
	return a.windowAway
}

// FreshnessDTO is a session's freshness as the window shows it: the
// choices it resolves to, whether the quick check is off, and the choices
// Settings offers. Go owns all of it; the frontend decodes nothing.
type FreshnessDTO struct {
	Choices             config.FreshnessPrefs `json:"choices"`
	Off                 bool                  `json:"off"`
	PeriodicSyncChoices []string              `json:"periodicSyncChoices"`
	MaxFetchAgeChoices  []string              `json:"maxFetchAgeChoices"`
	IdleSweepChoices    []string              `json:"idleSweepChoices"`
}

func freshnessDTO(f config.Freshness) FreshnessDTO {
	return FreshnessDTO{Choices: f.Choices, Off: f.Off(), PeriodicSyncChoices: config.PeriodicSyncChoices,
		MaxFetchAgeChoices: config.MaxFetchAgeChoices, IdleSweepChoices: config.IdleSweepChoices}
}

// GetFreshness returns the freshness of the session the window shows,
// each choice its own or the general or default one. Every ConfigDTO of a
// session carries the same in its freshness field.
func (a *App) GetFreshness() FreshnessDTO {
	p := a.clientPrefs().Get()
	return freshnessDTO(p.FreshnessFor(a.activeAlias()))
}

// GetPeriodicSync returns the quick check interval of the session the
// window shows: its own, or the general one, or the default (#385, #436).
func (a *App) GetPeriodicSync() string { return a.GetFreshness().Choices.PeriodicSync }

// SetPeriodicSync saves the quick check interval of the session the window
// shows. Other sessions and the general value keep theirs (#385).
func (a *App) SetPeriodicSync(interval string) error {
	return a.setFreshnessChoice(func(c *config.FreshnessPrefs) { c.PeriodicSync = interval },
		func(s *config.SessionPrefs) { s.PeriodicSync = interval })
}

// SetMaxFetchAge saves the maximum full-fetch age of the session the
// window shows.
func (a *App) SetMaxFetchAge(choice string) error {
	return a.setFreshnessChoice(func(c *config.FreshnessPrefs) { c.MaxFetchAge = choice },
		func(s *config.SessionPrefs) { s.MaxFetchAge = choice })
}

// SetIdleSweep saves whether the session the window shows runs the idle
// sweep: "on" or "off".
func (a *App) SetIdleSweep(choice string) error {
	return a.setFreshnessChoice(func(c *config.FreshnessPrefs) { c.IdleSweep = choice },
		func(s *config.SessionPrefs) { s.IdleSweep = choice })
}

// setFreshnessChoice checks the session's choices with one of them changed,
// through the same Resolve every host uses, saves that one in the session's
// own preferences and applies the result to every session.
func (a *App) setFreshnessChoice(change func(*config.FreshnessPrefs), store func(*config.SessionPrefs)) error {
	api := a.api(a.activeSession())
	p := a.clientPrefs().Get()
	choices := p.FreshnessChoicesFor(api.alias())
	change(&choices)
	if _, err := choices.Resolve(); err != nil {
		return err
	}
	err := api.updateSessionPrefs(store)
	a.syncTaskInterval()
	return err
}

// ─── A daemon's settings across a restart ──────────────────────

// daemonFreshnessName is the file in a daemon's state folder that keeps the
// last freshness choices a window sent, so the maximum fetch age and the
// idle sweep hold while no window is connected, across a restart.
const daemonFreshnessName = "freshness.json"

// keepDaemonFreshness applies the choices the daemon kept in stateDir, when
// valid, and keeps every choice it accepts from now on.
func keepDaemonFreshness(s *localSession, stateDir string, log io.Writer) {
	path := filepath.Join(stateDir, daemonFreshnessName)
	if data, err := os.ReadFile(path); err == nil {
		var prefs config.FreshnessPrefs
		f, err := config.Freshness{}, json.Unmarshal(data, &prefs)
		if err == nil {
			f, err = resolveHostFreshness(prefs)
		}
		if err != nil {
			fmt.Fprintf(log, "gitbox-server: daemon: ignoring %s: %s\n", daemonFreshnessName, userMsg(err))
		} else {
			s.setFreshness(f)
		}
	}
	s.fresh.mu.Lock()
	// persist runs under s.fresh.mu (setFreshness).
	s.fresh.persist = func(prefs config.FreshnessPrefs) {
		data, err := json.Marshal(prefs)
		if err == nil {
			err = writeFileAtomic(path, data)
		}
		if err != nil {
			fmt.Fprintf(log, "gitbox-server: daemon: %s cannot be written: %s\n", daemonFreshnessName, userMsg(err))
		}
	}
	s.fresh.mu.Unlock()
}
