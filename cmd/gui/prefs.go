package main

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// prefsStore reads and writes the client preferences: the keys of
// config.ClientPrefs, which belong to the machine that shows the window. No
// client key is read or written any other way, so the same code serves local
// mode, where they sit in the one gitbox.json, and remote mode (#233), where
// the server owns its host's file and the client keeps its own.
type prefsStore interface {
	// Get returns a detached copy of the preferences.
	Get() config.ClientPrefs
	// Update changes the preferences and saves them. It always saves; a
	// caller that only wants to save a real change checks Get first.
	Update(func(*config.ClientPrefs)) error
}

// clientPrefs returns the store. An App built without one (local mode and
// most tests) shares its config with the local backend.
func (a *App) clientPrefs() prefsStore {
	if a.prefs != nil {
		return a.prefs
	}
	return sharedPrefs{a.localSession}
}

// sharedPrefs is local mode: the preferences are the client keys of the one
// in-memory config, saved to the one file. Other processes on this machine
// save to that file too (a remote window, the terminals window), so a
// preference change starts from the preferences on disk and a domain save
// keeps them (savePrefs, saveConfig): neither reverts what another process
// saved (#240).
type sharedPrefs struct{ s *localSession }

func (s sharedPrefs) Get() config.ClientPrefs {
	s.s.mu.Lock()
	defer s.s.mu.Unlock()
	if s.s.cfg == nil {
		return config.ClientPrefs{}
	}
	return config.ExtractPrefs(s.s.cfg)
}

func (s sharedPrefs) Update(change func(*config.ClientPrefs)) error {
	s.s.mu.Lock()
	defer s.s.mu.Unlock()
	if s.s.cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	// Only the keys change touches change on disk: another process may
	// have saved the others since this one loaded the file (#240).
	return s.s.savePrefs(func(p *config.ClientPrefs) error {
		change(p)
		return config.ValidateRemotes(p.Remotes)
	})
}

// useOwnPrefsFile gives a process that writes no domain data, the terminals
// window, a preference store of its own on this machine's gitbox.json: each
// change reloads the file and writes only the preference keys (#240).
func (a *App) useOwnPrefsFile() {
	path := a.cfgPath
	if path == "" {
		path = config.DefaultV2Path()
	}
	a.prefs = newFilePrefs(path)
}

// filePrefs keeps the preferences in the client's own gitbox.json, apart
// from the backend's config. Non-local backends use it, and so do tests.
type filePrefs struct {
	mu      sync.Mutex
	path    string
	cfg     *config.Config
	loaded  bool   // the file parsed, so it is safe to save back (#60)
	loadErr string // why it did not, when the file exists
}

func newFilePrefs(path string) *filePrefs {
	f := &filePrefs{path: path, cfg: &config.Config{}}
	f.load()
	return f
}

// load re-reads the file. On failure it keeps the last good preferences in
// memory and blocks saving. Caller holds f.mu, except in newFilePrefs.
func (f *filePrefs) load() {
	cfg, err := config.Load(f.path)
	if err != nil {
		f.loaded = false
		f.loadErr = ""
		if !errors.Is(err, os.ErrNotExist) {
			f.loadErr = err.Error()
		}
		return
	}
	f.cfg, f.loaded, f.loadErr = cfg, true, ""
}

// Reload picks up edits made to the file outside this process.
func (f *filePrefs) Reload() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
}

func (f *filePrefs) Get() config.ClientPrefs {
	f.mu.Lock()
	defer f.mu.Unlock()
	return config.ExtractPrefs(f.cfg)
}

// Update reloads the file first and writes only the client keys back, so
// two windows that share the file overwrite as little of each other as
// possible. Two edits of the same preference are last-writer-wins. Like
// saveConfig, it refuses to save over a file it could not load (#60).
func (f *filePrefs) Update(change func(*config.ClientPrefs)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.load()
	if !f.loaded {
		if f.loadErr != "" {
			return fmt.Errorf("refusing to save preferences: %s not loaded (%s)", f.path, f.loadErr)
		}
		return fmt.Errorf("refusing to save preferences: %s not loaded", f.path)
	}
	// The reload, the change and the write run under the config lock, so
	// a domain save of another process never falls in between (#241).
	cfg, err := config.UpdateFile(f.path, func(c *config.Config) error {
		p := config.ExtractPrefs(c)
		change(&p)
		if err := config.ValidateRemotes(p.Remotes); err != nil {
			return err
		}
		config.ApplyPrefs(c, p)
		return nil
	})
	if err != nil {
		return err
	}
	f.cfg = cfg
	return nil
}

// overlayPrefs lays the client preferences over a config that came from the
// backend: the frontend sees the host's domain data with this machine's
// preferences, and the periodic sync, pull plan and sidebar values the
// session it shows resolves to (#385).
func (a *sessionAPI) overlayPrefs(dto *ConfigDTO) {
	tmp := config.Config{Global: dto.Global}
	p := a.clientPrefs().Get()
	config.ApplyPrefs(&tmp, p.ForSession(a.alias()))
	dto.Global = tmp.Global
	freshness := freshnessDTO(p.FreshnessFor(a.alias()))
	dto.Freshness = &freshness
}

// windowPerSession reports whether a window stores its geometry with the
// preferences of its default session (#385): the main window under the
// local session (global.local.window, falling back to global.window), a
// remote window in its remote's entry. It does in every view mode (#391):
// tabs, pill and separate windows show the local session in the same main
// window, so a change of view finds its last geometry.
func (a *App) windowPerSession() bool { return true }

// windowAlias is the alias of the window's default session, whose
// preferences hold the window's geometry: empty for the main window, the
// remote's for a remote window. The tab a window shows never changes it.
func (a *App) windowAlias() string { return a.sessions().defaultSession().alias }
