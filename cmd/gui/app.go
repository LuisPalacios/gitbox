package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/diag"
	"github.com/LuisPalacios/gitbox/pkg/doctor"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/gitignore"
	"github.com/LuisPalacios/gitbox/pkg/harness"
	"github.com/LuisPalacios/gitbox/pkg/i18n"
	"github.com/LuisPalacios/gitbox/pkg/identity"
	"github.com/LuisPalacios/gitbox/pkg/mirror"
	"github.com/LuisPalacios/gitbox/pkg/ops"
	"github.com/LuisPalacios/gitbox/pkg/provider"
	"github.com/LuisPalacios/gitbox/pkg/status"
	"github.com/LuisPalacios/gitbox/pkg/terminals"
	"github.com/LuisPalacios/gitbox/pkg/update"
)

// App is the Wails application struct. All exported methods become
// frontend bindings via window.go.main.App.<Method>().
type App struct {
	*localSession
	ctx               context.Context
	recoveryMu        sync.Mutex
	updateRecovery    *update.Recovery
	updateRecoveryErr error
	recoveryExpiry    *time.Timer
	// events carries every event to the frontend; nil means nopSink (see
	// events.go). startup installs the Wails sink.
	events      EventSink
	eventStream eventStream
	// backend replaces the backend of the window's session in tests; nil
	// means the session's own (session_manager.go).
	backend Backend
	// prefs holds the client preferences; nil means sharedPrefs on the
	// session, the client keys of cfg (see prefs.go).
	prefs  prefsStore
	timing startupTiming
	// view is how the main window shows its sessions (session_dispatch.go).
	view viewMode
	// launchArgs are the main window's launch arguments: domReady shows the
	// session an --open-session among them asks for (#388).
	launchArgs []string

	diagnostics        diag.Activity
	diagnosticsMu      sync.Mutex
	diagnosticsPreview string // guarded by diagnosticsMu
	// readOnly makes an App that changes nothing it reads: saveConfig
	// refuses and fetch skips the repair of a clone's .git/config. The
	// contract tests set it on the side that answers only reads, to prove a
	// read never saves; a server has its own (headlessShell.readOnly).
	readOnly bool
	// remote is the remote session this process was launched for
	// (--remote <alias>); nil in the local window. Only the session
	// manager reads it, and the backend above, when it builds the
	// process's sessions: everything else looks the session up
	// (activeRemote, activeAlias, be).
	remote *remoteSession
	// sessionManager owns the window's sessions; sessions() builds it.
	sessionsOnce   sync.Once
	sessionManager *SessionManager
	// checkAlias replaces ssh -G in tests; nil runs it.
	checkAlias func(ctx context.Context, alias string) error
	// windowGeom reads the window position and size; nil asks Wails. Tests
	// set it to run without a Wails runtime.
	windowGeom  func() (x, y, w, h int, ok bool)
	testMode    bool   // true when launched with --test-mode
	testCleanup func() // cleanup function for test-mode temp dir
	// windowMode selects which UI the frontend should render. Empty (or
	// "main") = the full gitbox app. "terminals" = the standalone Profile
	// editor sub-process spawned by OpenTerminalsManagerWindow (issue #69
	// — keeps the editor in its own OS window so the parent stays
	// interactive and the editor scrolls on its own).
	windowMode string
	// instanceLock is the id of the window's single-instance lock, which
	// its sessions' presence records for other processes (#377).
	instanceLock string

	// remotesIdle ends the Remote hosts window's process once it has been
	// hidden for remotesIdleTimeout (#330); see touchRemotesWindow.
	remotesIdleMu sync.Mutex
	remotesIdle   *time.Timer

	// terminalsCmd tracks the Profile-editor subprocess spawned by
	// OpenTerminalsManagerWindow (issue #69). Captured so the parent's
	// shutdown can tear it down — otherwise the editor window survives the
	// main app and an orphaned binary keeps holding the
	// com.luispalacios.gitbox.terminals SingleInstanceLock, which would
	// confuse a fresh launch. Guarded by terminalsMu to keep concurrent
	// click handlers safe.
	terminalsMu  sync.Mutex
	terminalsCmd *exec.Cmd

	toolsOnce      sync.Once
	toolsWG        sync.WaitGroup
	savedWindowPos *config.WindowState // window state pre-loaded from config

	// tasks is the shell's registry (#374): a local window's update check,
	// or the fleet checks a remote window drives on its host. The session's
	// checks are in its own registry (localSession.sessionTasks).
	tasks       taskRegistry
	taskPrefsMu sync.Mutex
}

// NewApp creates a new App instance.
func NewApp() *App {
	a := &App{timing: startupTiming{start: time.Now()}}
	a.localSession = newLocalSession(a)
	a.upstreamGone = make(map[string]bool)
	return a
}

// ─── Lifecycle ────────────────────────────────────────────────

// startSession starts a run of the session (#373): it opens the refresh
// run and loads the config and the credential audit. It is the local
// backend's Init: the GUI calls it from startup, gitbox-server when it
// serves. After closeSession it starts the session again in the same
// process, once every worker of the previous run has returned. The host
// never runs it alongside the session's requests or closeSession.
func (s *localSession) startSession(ctx context.Context) {
	s.startRefresh()
	s.initLocal(ctx)
}

// initLocal loads the config and the credential audit, forgetting the
// outcome of an earlier load.
func (s *localSession) initLocal(context.Context) {
	s.cfgLoaded, s.cfgLoadError = false, ""
	if s.cfgPath == "" {
		s.cfgPath = config.DefaultV2Path()
	}
	cfg, _, base, err := config.LoadRevision(s.cfgPath, false)
	s.setRevision(base)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			// Config exists but failed to parse — store error for the frontend to display.
			s.cfgLoadError = fmt.Sprintf("Failed to load %s:\n%v", s.cfgPath, err)
			fmt.Fprintf(os.Stderr, "warning: %s\n", s.cfgLoadError)
		}
		// Config doesn't exist or is unreadable — start with empty config for onboarding.
		cfg = &config.Config{
			Schema:   "https://raw.githubusercontent.com/LuisPalacios/gitbox/main/json/gitbox.schema.json",
			Version:  config.CurrentVersion,
			Accounts: make(map[string]config.Account),
			Sources:  make(map[string]config.Source),
		}
	} else {
		s.cfgLoaded = true
		s.shell.markStartup("decode")
		if s.testFirstRun {
			cfg.Global.Roots = nil
			s.testFirstRun = false
		}
	}
	s.cfg = cfg
	s.loadStatusSnapshot()
	s.refreshCredentialAudit()
}

// closeSession ends the run of the session: it stops the session's
// scheduled checks and the refresh workers and waits for the checks to
// return. The shell's checks keep running (#374). It is the local
// backend's Close; startSession starts the session again, and the host
// starts its checks again with startTasks. It keeps the status the session
// shows for the next launch (#360).
func (s *localSession) closeSession() {
	s.sessionTasks.stop()
	s.stopRefresh()
	s.sessionTasks.wait()
	s.saveStatusSnapshot()
}

// saveConfig persists the in-memory config to disk, with the client
// preferences that are on disk (mergeDiskPrefs). A conflicting file revision
// reloads the file and returns config.ChangedError. It refuses to save on a
// read-only server, and when the config was not successfully loaded — the
// guard prevents the empty default fabricated in startup() from being
// written over a real file we failed to parse, which would destroy the
// user's data (see issue #60).
//
// Caller must hold s.mu.
func (s *localSession) saveConfig() error {
	if err := s.saveRefused(); err != nil {
		return err
	}
	h, err := s.cfgBase.Save(s.cfg, s.cfgPath, s.mergeDiskPrefs)
	if err != nil {
		if isConfigChanged(err) {
			s.reloadAfterConflict()
		}
		return err
	}
	s.setRevision(h)
	return nil
}

// isConfigChanged reports whether a save was refused because another
// process saved the config meanwhile (#241).
func isConfigChanged(err error) bool {
	_, ok := errors.AsType[*config.ChangedError](err)
	return ok
}

// reloadAfterConflict replaces the config in memory with the file, keeping
// the pointer, after a save was refused (#241): the change that conflicted
// is dropped, and the window shows what the other process saved. If the file no longer loads,
// clear the pending mutation and block edits until recovery. Caller holds s.mu.
func (s *localSession) reloadAfterConflict() {
	fresh, _, base, err := config.LoadRevision(s.cfgPath, false)
	s.setRevision(base)
	if err != nil {
		s.cfgLoaded = false
		s.cfgLoadError = userMsg(err)
		*s.cfg = config.Config{Version: config.CurrentVersion, Accounts: make(map[string]config.Account), Sources: make(map[string]config.Source)}
		return
	}
	s.cfgLoaded, s.cfgLoadError = true, ""
	s.refreshPRConfigLocked(fresh)
	*s.cfg = *fresh
}

// commitConfig applies change to the live config and saves it through
// saveConfig, all under s.mu, and returns a copy of the result (#173). It is
// how work that ran on a snapshot outside the lock writes its outcome: the
// change re-checks what it needs against the live config. A failing change
// or a refused save restores the config as it was, keeping the pointer.
func (s *localSession) commitConfig(change func(*config.Config) error) (*config.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.saveRefused(); err != nil {
		return nil, err
	}
	before, err := s.cfg.Clone()
	if err != nil {
		return nil, err
	}
	if err := change(s.cfg); err != nil {
		*s.cfg = *before
		return nil, err
	}
	if err := s.saveConfig(); err != nil {
		if !isConfigChanged(err) {
			// A conflict already reloaded the file; anything else restores.
			*s.cfg = *before
		}
		return nil, err
	}
	return s.cfg.Clone()
}

// snapshotLocked is a copy of the config for work that runs after s.mu is
// released (#173): nothing may keep the live pointer, or a map inside it,
// once the lock is gone. A copy that cannot be made (the config does not
// encode) is logged and replaced by an empty config, so the work finds
// nothing instead of touching live state. Caller holds s.mu.
func (s *localSession) snapshotLocked() *config.Config {
	snap, err := s.cfg.Clone()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: config snapshot failed: %v\n", err)
		return &config.Config{Accounts: map[string]config.Account{}, Sources: map[string]config.Source{}, Mirrors: map[string]config.Mirror{}}
	}
	return snap
}

// savePrefs changes the client preferences and saves (#240). It starts
// from the preferences on disk, not from the ones in memory, so it changes
// only what change changes. When saving is refused, the change still
// applies in memory and the refusal is returned. Caller holds s.mu.
func (s *localSession) savePrefs(change func(*config.ClientPrefs) error) error {
	apply := func() error {
		p := config.ExtractPrefs(s.cfg)
		if err := change(&p); err != nil {
			return err
		}
		config.ApplyPrefs(s.cfg, p)
		return nil
	}
	if refused := s.saveRefused(); refused != nil {
		if err := apply(); err != nil {
			return err
		}
		return refused
	}
	save := func() (config.FileRevision, error) {
		return s.cfgBase.Save(s.cfg, s.cfgPath, func(onDisk *config.Config) error {
			_ = s.mergeDiskPrefs(onDisk)
			return apply()
		})
	}
	h, err := save()
	if err != nil {
		var ce *config.ChangedError
		if !errors.As(err, &ce) || ce.Locked {
			return err
		}
		// Another process saved a domain change meanwhile. A preference
		// change does not touch the domain, so it applies on top of the
		// file once reloaded (#241).
		s.reloadAfterConflict()
		if !s.cfgLoaded {
			return err
		}
		if h, err = save(); err != nil {
			if isConfigChanged(err) {
				s.reloadAfterConflict()
			}
			return err
		}
	}
	s.setRevision(h)
	return nil
}

// saveRefused is why saveConfig would refuse, or nil. Caller holds s.mu.
func (s *localSession) saveRefused() error {
	if s.shell.isReadOnly() {
		return &remoteError{remoteReadOnly, "the remote is read-only: nothing is saved on the host"}
	}
	if !s.cfgLoaded {
		if s.cfgLoadError != "" {
			return fmt.Errorf("refusing to save: config not loaded (%s)", s.cfgLoadError)
		}
		return fmt.Errorf("refusing to save: config not loaded")
	}
	return nil
}

// mergeDiskPrefs keeps client settings saved by other windows. Caller holds s.mu.
func (s *localSession) mergeDiskPrefs(onDisk *config.Config) error {
	if onDisk != nil {
		config.PreserveClientPrefs(s.cfg, onDisk)
	}
	return nil
}

// ─── Update ──────────────────────────────────────────────────

// UpdateInfo is the frontend-friendly update check result.
type UpdateInfo struct {
	Available bool   `json:"available"`
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	URL       string `json:"url"`
	// SelfUpdate is false for builds that only notify (the AppImage):
	// the frontend then opens URL instead of calling ApplyUpdate.
	SelfUpdate bool `json:"selfUpdate"`
}

func (a *App) updateOpts() update.Options {
	return update.Options{
		CurrentVersion: update.ResolveVersion(version),
		Repo:           "LuisPalacios/gitbox",
	}
}

// checkForUpdate emits "update:available" if a newer version exists.
// Network errors and rate limits stay silent: no pill, no error.
func (a *App) checkForUpdate(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	result, err := update.CheckLatest(ctx, a.updateOpts())
	if err != nil || !result.Available {
		return err
	}

	info := UpdateInfo{
		Available:  true,
		Current:    result.Current,
		Latest:     result.Latest,
		SelfUpdate: update.SelfUpdateSupported(),
	}
	if result.Release != nil {
		info.URL = result.Release.HTMLURL
	}
	emit(a.newOperation(), "update:available", info)
	return nil
}

// GetOS returns the GOOS of the machine that shows the window, for its
// shortcut labels and wording: "darwin", "windows", "linux". The host's own
// is StartupSnapshot.ServerOS; Backend.GetOS is what a server answers.
func (a *sessionAPI) GetOS() string { return a.shell.getOSLocal() }

// getOSLocal is the local backend's GetOS.
func (s *localSession) getOSLocal() string {
	return runtime.GOOS
}

// getAppVersion formats the version of this application build.
func (a *App) getAppVersion() string {
	v, c := version, commit

	// If not set by ldflags, try to detect from git at runtime.
	if v == "dev" {
		// git.Inherit keeps Homebrew dirs on PATH for macOS.
		if res, err := git.Run(context.Background(), git.Request{Args: []string{"describe", "--tags", "--always"}, Env: git.Inherit}); err == nil {
			if tag := strings.TrimSpace(string(res.Stdout)); tag != "" {
				v = tag + "-dev"
			}
		}
	}
	if c == "none" {
		if res, err := git.Run(context.Background(), git.Request{Args: []string{"rev-parse", "--short", "HEAD"}, Env: git.Inherit}); err == nil {
			if sha := strings.TrimSpace(string(res.Stdout)); sha != "" {
				c = sha
			}
		}
	}

	return formatAppVersion(v, c)
}

func formatAppVersion(v, c string) string {
	if v == "dev" {
		return fmt.Sprintf("dev-%s", c)
	}
	return fmt.Sprintf("%s (%s)", v, c[:minInt(7, len(c))])
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// setRevision advances the status snapshot when saved domain data changes.
// A status resumed from the last launch (#360) belonged to the old domain.
func (s *localSession) setRevision(next config.FileRevision) {
	if !s.cfgBase.SameDomain(next) {
		s.shell.bumpEventRevision(&s.configRevision)
		s.resume = nil
	}
	s.cfgBase = next
}

// ─── Config ───────────────────────────────────────────────────

// ConfigDTO is the JSON-friendly config sent to the frontend.
type ConfigDTO struct {
	Revision uint64                    `json:"revision"`
	Version  int                       `json:"version"`
	Global   config.GlobalConfig       `json:"global"`
	Accounts map[string]config.Account `json:"accounts"`
	Sources  map[string]SourceDTO      `json:"sources"`
	Mirrors  map[string]MirrorDTO      `json:"mirrors"`

	// PathConflicts lists configured entries that share a folder on this host.
	PathConflicts []config.PathConflict `json:"pathConflicts,omitempty"`
}

// SourceDTO mirrors config.Source but exposes repos as a map.
type SourceDTO struct {
	Account   string                 `json:"account"`
	Folder    string                 `json:"folder,omitempty"`
	Repos     map[string]config.Repo `json:"repos"`
	RepoOrder []string               `json:"repoOrder"`
}

// MirrorDTO exposes a mirror group to the frontend.
type MirrorDTO struct {
	AccountSrc string                       `json:"account_src"`
	AccountDst string                       `json:"account_dst"`
	Repos      map[string]config.MirrorRepo `json:"repos"`
	RepoOrder  []string                     `json:"repoOrder"`
}

// MirrorStatusResult is the per-repo live mirror status sent to the frontend.
type MirrorStatusResult struct {
	MirrorKey  string `json:"mirrorKey"`
	RepoKey    string `json:"repoKey"`
	Direction  string `json:"direction"`
	OriginAcct string `json:"originAcct"`
	BackupAcct string `json:"backupAcct"`
	SyncStatus string `json:"syncStatus"`
	HeadCommit string `json:"headCommit"`
	OriginHead string `json:"originHead"`
	BackupHead string `json:"backupHead"`
	Warning    string `json:"warning"`
	NeedsSetup bool   `json:"needsSetup"`
	Error      string `json:"error"`
}

// MirrorSetupResult is sent to the frontend after a mirror setup attempt.
type MirrorSetupResult struct {
	MirrorKey    string `json:"mirrorKey"`
	RepoKey      string `json:"repoKey"`
	Created      bool   `json:"created"`
	Mirrored     bool   `json:"mirrored"`
	Method       string `json:"method"`
	Instructions string `json:"instructions"`
	Error        string `json:"error"`
}

// MirrorCredentialCheck reports whether an account has tokens needed for mirrors.
type MirrorCredentialCheck struct {
	AccountKey     string `json:"accountKey"`
	HasMirrorToken bool   `json:"hasMirrorToken"`
	NeedsPAT       bool   `json:"needsPat"`
	Message        string `json:"message"`
}

// GetConfig returns the full configuration for the frontend.
func (a *sessionAPI) GetConfig() (ConfigDTO, error) {
	dto, err := a.be().GetConfig()
	if err != nil {
		return ConfigDTO{}, err
	}
	a.overlayPrefs(&dto)
	return dto, nil
}

// getConfigLocal is the local backend's GetConfig.
func (s *localSession) getConfigLocal() (ConfigDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.configDTO()
}

// configDTO detaches the response from mutable config before Wails serializes it.
// Caller holds s.mu.
func (s *localSession) configDTO() (ConfigDTO, error) {
	conflicts := s.auditClonePathsLocked(s.hostLog)
	sources := make(map[string]SourceDTO, len(s.cfg.Sources))
	for key, src := range s.cfg.Sources {
		sources[key] = SourceDTO{Account: src.Account, Folder: src.Folder, Repos: src.Repos, RepoOrder: src.OrderedRepoKeys()}
	}
	dto := ConfigDTO{Revision: s.configRevision, Version: s.cfg.Version, Global: s.cfg.Global, Accounts: s.cfg.Accounts,
		Sources: sources, Mirrors: buildMirrorsDTO(s.cfg)}
	dto.PathConflicts = conflicts
	data, err := json.Marshal(dto)
	if err != nil {
		return ConfigDTO{}, fmt.Errorf("copying config: %w", err)
	}
	var detached ConfigDTO
	if err := json.Unmarshal(data, &detached); err != nil {
		return ConfigDTO{}, fmt.Errorf("copying config: %w", err)
	}
	return detached, nil
}

// StartupSnapshot contains only information available without disk scanning,
// subprocesses or provider requests.
type StartupSnapshot struct {
	EventWatermark     uint64               `json:"eventWatermark"`
	Config             ConfigDTO            `json:"config"`
	Nesting            map[string]string    `json:"nesting"`
	ConfigPath         string               `json:"configPath"`
	AppVersion         string               `json:"appVersion"`
	OS                 string               `json:"os"`
	CredentialFindings []credential.Finding `json:"credentialFindings"`
	// OS is the system of the machine that shows the window, ServerOS that
	// of the host whose data it shows. Both are runtime.GOOS in a local
	// window.
	ServerOS string `json:"serverOS"`
	// ServerVersion is the build of the gitbox-server this window talks
	// to, as it stated it in the handshake. Empty in a local window.
	ServerVersion string `json:"serverVersion,omitempty"`
	// RemoteAlias is the remote this window shows. Empty in a local window.
	RemoteAlias string `json:"remoteAlias,omitempty"`
	// StatusResume is the local session's status from its last launch,
	// when it is fresh (#360). Never set for a remote session: its host
	// keeps its own status.
	StatusResume *StatusResumeDTO `json:"statusResume,omitempty"`
}

// GetStartupSnapshot keeps preferences, configured rows and nesting consistent
// in the first frontend update. Pending status never delays this response.
func (a *sessionAPI) GetStartupSnapshot() (StartupSnapshot, error) {
	snap, err := a.be().GetStartupSnapshot()
	if err != nil {
		return StartupSnapshot{}, err
	}
	a.overlayPrefs(&snap.Config)
	a.shell.syncTaskInterval()
	snap.ServerOS = snap.OS
	if remote, ok := a.be().(*RemoteBackend); ok {
		snap.StatusResume = nil
		snap.AppVersion = a.shell.getAppVersion()
		snap.ServerVersion = remote.ServerVersion()
		snap.ServerOS = identifier(snap.OS)
		snap.OS = a.shell.getOSLocal()
	}
	a.shell.timing.mark("snapshot")
	snap.RemoteAlias = a.alias()
	return snap, nil
}

// getStartupSnapshotLocal is the local backend's GetStartupSnapshot.
func (s *localSession) getStartupSnapshotLocal() (StartupSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := s.configDTO()
	if err != nil {
		return StartupSnapshot{}, err
	}
	nesting := make(map[string]string)
	for child, parent := range status.ComputeNesting(s.cfg).ParentOf {
		nesting[child.Source+"/"+child.Repo] = parent.Source + "/" + parent.Repo
	}
	stream := s.shell.operationStream()
	stream.mu.Lock()
	watermark := stream.sequence
	stream.mu.Unlock()
	return StartupSnapshot{EventWatermark: watermark, Config: cfg, Nesting: nesting, ConfigPath: s.cfgPath, AppVersion: formatAppVersion(version, commit), OS: runtime.GOOS, CredentialFindings: slices.Clone(s.credentialFindings), StatusResume: s.statusResumeDTO()}, nil
}

// ReloadConfig re-reads the config from disk. Call after external edits
// or when the window regains focus.
func (a *sessionAPI) ReloadConfig() (ConfigDTO, error) {
	dto, err := a.be().ReloadConfig()
	if err != nil {
		return ConfigDTO{}, err
	}
	// A store with its own file re-reads it too; the shared one was just
	// reloaded with the backend's config.
	if r, ok := a.clientPrefs().(interface{ Reload() }); ok {
		r.Reload()
	}
	a.overlayPrefs(&dto)
	a.shell.syncTaskInterval()
	return dto, nil
}

// reloadConfigLocal is the local backend's ReloadConfig.
func (s *localSession) reloadConfigLocal() (ConfigDTO, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg, _, base, err := config.LoadRevision(s.cfgPath, false)
	if err != nil {
		return ConfigDTO{}, fmt.Errorf("reloading config: %w", err)
	}
	s.refreshPRConfigLocked(cfg)
	s.cfg = cfg
	s.setRevision(base)
	s.cfgLoaded, s.cfgLoadError = true, ""
	s.pathsAudited = false

	return s.configDTO()
}

func buildMirrorsDTO(cfg *config.Config) map[string]MirrorDTO {
	mirrors := make(map[string]MirrorDTO, len(cfg.Mirrors))
	for key, m := range cfg.Mirrors {
		mirrors[key] = MirrorDTO{
			AccountSrc: m.AccountSrc,
			AccountDst: m.AccountDst,
			Repos:      m.Repos,
			RepoOrder:  m.OrderedRepoKeys(),
		}
	}
	return mirrors
}

// GetConfigPath returns the path to the config file.
func (a *sessionAPI) GetConfigPath() string { return a.be().GetConfigPath() }

// getConfigPathLocal is the local backend's GetConfigPath.
func (s *localSession) getConfigPathLocal() string {
	return s.cfgPath
}

// OpenFileInEditor opens a file with the OS default application.
// On Windows we route through `cmd /c start`; HideWindow hides the cmd.exe
// host without affecting the grandchild GUI (start → ShellExecute spawns
// the target with its own STARTUPINFO, so SW_HIDE does not cascade).
//
// A session without a local editor refuses it: the file of a remote
// session is the host's (#243).
func (a *App) OpenFileInEditor(path string) error {
	if err := refuseWithout(a.capabilities().LocalEditor); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch {
	case isWindows():
		cmd = exec.Command("cmd", "/c", "start", "", path)
		git.HideWindow(cmd)
	case isDarwin():
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// openRepoGitConfig opens an extensionless Git config as text.
func (a *App) openRepoGitConfig(configPath string) error {
	var cmd *exec.Cmd
	switch {
	case isWindows():
		cmd = exec.Command("notepad.exe", configPath)
	case isDarwin():
		cmd = exec.Command("open", "-t", configPath)
	default:
		return a.OpenFileInEditor(configPath)
	}
	git.HideWindow(cmd)
	return cmd.Start()
}

// OpenInExplorer reveals a folder in the OS file manager. A session without
// a file manager refuses it: there is no local file manager for a remote
// host (#243).
func (a *App) OpenInExplorer(path string) error {
	if err := refuseWithout(a.capabilities().FileManager); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch {
	case isWindows():
		native := filepath.FromSlash(path)
		cmd = exec.Command("explorer", native)
	case isDarwin():
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// OpenInBrowser opens a link in the default browser through the funnel
// (external.go): https at once, http only when confirmed, nothing else. An
// unconfirmed http link comes back as NeedsConfirm, and the frontend asks.
func (a *App) OpenInBrowser(url string, confirmed bool) (ExternalOpenDTO, error) {
	return openExternalDTO(url, confirmed)
}

// resolveAccountFolder returns the absolute path to the account's parent
// folder: <root>/<source folder> of the account's source (the one keyed like
// the account, else the first in order). Returns an error if the account key
// is unknown or the folder does not exist on disk.
func (s *localSession) resolveAccountFolder(accountKey string) (string, error) {
	s.mu.Lock()
	_, ok := s.cfg.Accounts[accountKey]
	path := accountFolder(s.cfg, accountKey)
	s.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("account %q not found", accountKey)
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("account folder does not exist: %s", path)
		}
		return "", fmt.Errorf("account folder %s: %w", path, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("account folder is not a directory: %s", path)
	}
	return path, nil
}

// OpenAccountFolder reveals the account's parent folder in the OS file
// manager. Errors if the folder does not exist yet (no repos cloned). A
// session without a file manager refuses it, like OpenInExplorer.
func (a *sessionAPI) OpenAccountFolder(accountKey string) error {
	if err := refuseWithout(a.capabilities().FileManager); err != nil {
		return err
	}
	return a.be().OpenAccountFolder(accountKey)
}

// accountFolderLocal is the local backend's AccountFolder.
func (s *localSession) accountFolderLocal(accountKey string) (string, error) {
	return s.resolveAccountFolder(accountKey)
}

// openAccountFolderLocal is the local backend's OpenAccountFolder.
func (s *localSession) openAccountFolderLocal(accountKey string) error {
	path, err := s.resolveAccountFolder(accountKey)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch {
	case isWindows():
		native := filepath.FromSlash(path)
		cmd = exec.Command("explorer", native)
	case isDarwin():
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// OpenAccountInApp opens the account's parent folder in a specific editor.
// In a session that launches over ssh the host resolves the folder and this
// computer opens it in an editor that supports remote folders (#243).
func (a *sessionAPI) OpenAccountInApp(accountKey string, command string) error {
	if a.capabilities().SSHLaunch {
		dir, err := a.remoteAccountFolder(accountKey)
		if err != nil {
			return err
		}
		return a.openRemoteEditor(dir, command)
	}
	return a.be().OpenAccountInApp(accountKey, command)
}

// openAccountInAppLocal is the local backend's OpenAccountInApp.
func (s *localSession) openAccountInAppLocal(accountKey string, command string) error {
	if command == "" {
		return fmt.Errorf("command is required")
	}
	path, err := s.resolveAccountFolder(accountKey)
	if err != nil {
		return err
	}
	cmd := exec.Command(command, path)
	cmd.Env = git.Environ() // Homebrew PATH for macOS — do not remove.
	git.HideWindow(cmd)
	return cmd.Start()
}

// OpenAccountInBrowser opens the provider profile page for the account. The
// backend, which may be on another host, resolves the link; this machine
// opens it through the funnel.
func (a *sessionAPI) OpenAccountInBrowser(accountKey string, confirmed bool) (ExternalOpenDTO, error) {
	url, err := a.be().OpenAccountInBrowser(accountKey)
	if err != nil {
		return ExternalOpenDTO{}, err
	}
	return openExternalDTO(url, confirmed)
}

// openAccountInBrowserLocal is the local backend's OpenAccountInBrowser: it
// resolves the link and opens nothing.
func (s *localSession) openAccountInBrowserLocal(accountKey string) (string, error) {
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("account %q not found", accountKey)
	}
	return git.AccountProfileURL(acct.URL, acct.Username), nil
}

// repoWebURL resolves the provider web page for a configured repo from the
// authoritative in-memory config: <account url>/<owner>/<name>, the same
// shape git.RepoWebURL produces (#79).
func (s *localSession) repoWebURL(sourceKey, repoKey string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.cfg.Sources[sourceKey]
	if !ok {
		return "", fmt.Errorf("source %q not found", sourceKey)
	}
	if _, ok := src.Repos[repoKey]; !ok {
		return "", fmt.Errorf("repo %q not found in source %q", repoKey, sourceKey)
	}
	acct, ok := s.cfg.Accounts[src.Account]
	if !ok {
		return "", fmt.Errorf("account %q not found", src.Account)
	}
	return git.RepoWebURL(acct.URL, repoKey), nil
}

// OpenRepoInBrowser opens the provider page for a configured repo. The URL
// is resolved by the backend so a stale frontend store can never turn the
// action into a silent no-op; lookup failures come back as errors the UI
// shows in a dialog. This machine opens the link through the funnel.
func (a *sessionAPI) OpenRepoInBrowser(sourceKey, repoKey string, confirmed bool) (ExternalOpenDTO, error) {
	url, err := a.be().OpenRepoInBrowser(sourceKey, repoKey)
	if err != nil {
		return ExternalOpenDTO{}, err
	}
	return openExternalDTO(url, confirmed)
}

// openRepoInBrowserLocal is the local backend's OpenRepoInBrowser: it
// resolves the link and opens nothing.
func (s *localSession) openRepoInBrowserLocal(sourceKey, repoKey string) (string, error) {
	return s.repoWebURL(sourceKey, repoKey)
}

// resolveRepoPath looks up a repo's local path from config. Returns ("", error) if not found.
func (s *localSession) resolveRepoPath(sourceKey, repoKey string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.cfg.Sources[sourceKey]
	if !ok {
		return "", fmt.Errorf("source %q not found", sourceKey)
	}
	repo, ok := src.Repos[repoKey]
	if !ok {
		return "", fmt.Errorf("repo %q not found", repoKey)
	}
	return status.RepoPath(s.cfg, sourceKey, repoKey, repo), nil
}

// OpenInApp opens a folder in a specific application (e.g. VS Code).
// On Windows, editor launchers like code.cmd/cursor.cmd are batch wrappers;
// HideWindow prevents the hosting cmd.exe from flashing before the GUI spawns.
//
// In a remote window the path is the host's: an editor that supports remote
// folders opens it over ssh, and any other is refused (#243).
func (a *App) OpenInApp(path string, command string) error {
	if command == "" {
		return fmt.Errorf("command is required")
	}
	if a.capabilities().SSHLaunch {
		return a.api(a.activeSession()).openRemoteEditor(path, command)
	}
	return startEditor([]string{command, path})
}

// startEditor starts an editor's argv, with the Homebrew-augmented PATH on
// macOS and no console window on Windows.
func startEditor(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = git.Environ() // Homebrew PATH for macOS — do not remove.
	git.HideWindow(cmd)
	return cmd.Start()
}

// lookPathWithBrewPATH resolves a command using the Homebrew-augmented PATH.
// On macOS, GUI apps inherit a minimal PATH that excludes /opt/homebrew/bin
// and /usr/local/bin, so editors installed via Homebrew (code, cursor, zed)
// are invisible to exec.LookPath. This helper sets the augmented env for the
// lookup, falling back to the standard LookPath on non-macOS platforms.
//
// When PATH still misses, macOS and Linux also probe ~/.local/bin: the
// native Claude Code and Antigravity CLI installers drop their binaries
// there, and a GUI launched from the Dock or a desktop menu doesn't inherit
// the shell rc that adds it to PATH. I use the shared resolver without
// changing the process environment while background detection runs.
func lookPathWithBrewPATH(command string) (string, error) {
	if path := doctor.Lookup(command); path != "" {
		return path, nil
	}
	return "", &exec.Error{Name: command, Err: exec.ErrNotFound}
}

// knownEditors lists editors to auto-detect on PATH.
//
// Cursor is deliberately absent — it's detected as an AI harness via
// pkg/harness/tools-directory.md so it surfaces under the AI tools menu
// instead of the editor menu. Same rationale for Windsurf and Cline.
// Editor entries whose name collides with an AI harness name are pruned
// on every syncEditors run (see the claimedByHarness set below).
var knownEditors = []config.EditorEntry{
	{Name: "VS Code", Command: "code"},
	{Name: "Zed", Command: "zed"},
}

// syncDetected merges detected editors and terminal profiles into the config
// after the first render. syncProfiles fills the terminal apps, shells
// and profiles that the Terminals manager and the launcher menus render; it
// saves only when something changed.
func (a *App) syncDetected() {
	a.syncEditors()
	a.syncProfiles()
}

// syncEditors merges detected editors into the config's global.editors array.
// - Deduplicates existing entries by name (keeps the first occurrence)
// - Appends any detected editor not already present (matched by name)
// - Writes the full resolved path so users see a concrete example
// - Saves config only if changes were made
func (a *App) syncEditors() {
	detected := make([]config.EditorEntry, 0, len(knownEditors))
	for _, known := range knownEditors {
		if fullPath, err := lookPathWithBrewPATH(known.Command); err == nil {
			detected = append(detected, config.EditorEntry{Name: known.Name, Command: fullPath})
		}
	}
	store := a.clientPrefs()
	if _, changed := mergeEditors(store.Get().Editors, detected); !changed {
		return
	}
	_ = store.Update(func(p *config.ClientPrefs) {
		p.Editors, _ = mergeEditors(p.Editors, detected)
	})
}

// mergeEditors returns current with duplicates and harness-claimed names
// removed and the missing detected editors appended, and whether that
// differs from current.
func mergeEditors(current, detected []config.EditorEntry) (merged []config.EditorEntry, changed bool) {
	// Names claimed by AI harnesses (Cursor, Windsurf, Cline, …). Any editor
	// entry with one of these names is pruned — those tools surface under
	// the AI harness menu instead, and duplicating them as editors was
	// confusing (see #23 feedback).
	claimedByHarness := make(map[string]bool, len(knownAIHarnesses))
	for _, h := range knownAIHarnesses {
		claimedByHarness[h.Name] = true
	}

	// Step 1: deduplicate existing entries by name (keep first occurrence),
	// dropping any entry whose name is claimed by the harness list.
	seenName := make(map[string]bool)
	for _, e := range current {
		if claimedByHarness[e.Name] {
			continue
		}
		if seenName[e.Name] {
			continue
		}
		seenName[e.Name] = true
		merged = append(merged, e)
	}

	changed = len(merged) != len(current)

	// Step 2: append any detected editor not already present. Skip any
	// candidate whose name overlaps the harness list — defence in depth;
	// knownEditors already excludes them, but new contributors editing the
	// directory shouldn't have to remember to also edit knownEditors.
	for _, editor := range detected {
		if claimedByHarness[editor.Name] || seenName[editor.Name] {
			continue
		}
		merged = append(merged, editor)
		seenName[editor.Name] = true
		changed = true
	}
	if !changed {
		return current, false
	}
	return merged, true
}

// sanitizeWindowsTerminalEnv scrubs MSYS / Git-Bash artefacts from the env
// before handing it to a child terminal. When the GUI itself is launched
// from Git Bash (dev workflow), env vars like LOCALAPPDATA, APPDATA, TEMP
// etc. are inherited in posix form ("/c/Users/..."), which breaks Windows-
// native tools like oh-my-posh in the spawned shell. Production launches
// (from Explorer / Start Menu) are unaffected — sanitisation is a no-op on
// a clean env.
//
// The drop list also covers Unix-convention env vars that native Windows
// shells never set (HOME, SHELL, OSTYPE, HOSTNAME, LOGNAME) plus MinGW /
// Git-Bash-specific scaffolding (MINGW_CHOST, MINGW_PACKAGE_PREFIX,
// MINGW_PREFIX, EXEPATH, MSYSCON). Their mere presence is what oh-my-posh
// uses to detect "I'm running in a Unix-ish shell" and switch into the
// code path that invokes `cygpath` to canonicalize paths. Since `cygpath`
// lives in Git's `usr\bin` (not on the standard Windows PATH), every such
// detection then fails with
//
//	Failed to convert Cygwin path due to exec:
//	cygpath: executable file not found in %PATH%
//
// at $PROFILE time. Dropping those vars restores Windows-native behaviour
// regardless of how gitbox itself was started. TERM / TERM_PROGRAM are
// intentionally NOT dropped — host terminals (WezTerm, WT, …) set them on
// the spawned pane after creation, and that's legitimate.
func sanitizeWindowsTerminalEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		key, val, ok := strings.Cut(e, "=")
		if !ok {
			out = append(out, e)
			continue
		}
		switch strings.ToUpper(key) {
		case
			// MSYS / MSYS2 markers.
			"MSYSTEM", "MSYS", "MSYS2_PATH_TYPE", "MSYS_NO_PATHCONV",
			"MSYSCON",
			// Unix-convention env vars Windows-native shells never set.
			"HOME", "SHELL", "OSTYPE", "HOSTNAME", "LOGNAME",
			// MinGW / Git-Bash scaffolding.
			"MINGW_CHOST", "MINGW_PACKAGE_PREFIX", "MINGW_PREFIX",
			"EXEPATH":
			continue
		case "LOCALAPPDATA", "APPDATA", "USERPROFILE", "HOMEPATH",
			"TEMP", "TMP", "PROGRAMFILES", "PROGRAMDATA":
			val = msysToWindowsPath(val)
		}
		out = append(out, key+"="+val)
	}
	return out
}

// msysToWindowsPath converts a single MSYS path ("/c/Users/foo") to Windows
// form ("C:\\Users\\foo"). Values already in Windows form or not matching
// the /<drive>/... shape are returned unchanged.
func msysToWindowsPath(p string) string {
	if len(p) < 2 || p[0] != '/' {
		return p
	}
	c := p[1]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		return p
	}
	if len(p) > 2 && p[2] != '/' {
		return p
	}
	rest := ""
	if len(p) > 2 {
		rest = p[2:]
	}
	return strings.ToUpper(string(c)) + ":" + strings.ReplaceAll(rest, "/", `\`)
}

// ─── AI Harnesses ──────────────────────────────────────────────────────────

// AIHarnessInfo describes an available AI CLI harness for the frontend.
type AIHarnessInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// knownAIHarnesses is the embedded catalog of auto-detectable harnesses,
// read once at process start from pkg/harness/tools-directory.md. The
// GUI only needs the names here (syncEditors uses them to
// keep Cursor out of the editor list); detection itself lives in
// harness.Sync.
//
// To add or remove an auto-detected harness, edit
// pkg/harness/tools-directory.md rather than this file.
var knownAIHarnesses = harness.KnownTools()

// harnessLookupFn resolves a harness command to a path. Package-level so
// tests can swap in a deterministic fake instead of probing the real host.
var harnessLookupFn harness.LookupFunc = harness.DefaultLookup

// syncAIHarnessesLocal is the local backend's SyncAIHarnesses. It reconciles
// config's global.ai_harnesses with the embedded catalog and the host (see
// pkg/harness.Sync for the rules: catalog order, missing flag instead of
// deletion, user entries untouched). The host probe runs outside s.mu on a
// snapshot so PATH lookups never block other state reads; the result is
// applied only if nobody replaced the list meanwhile (ReloadConfig /
// RepairConfig / RestoreFromBackup swap s.cfg wholesale — in that case the
// next pass simply re-syncs the new config). Returns whether config changed
// and was saved.
func (s *localSession) syncAIHarnessesLocal() bool {
	s.mu.Lock()
	if s.cfg == nil {
		s.mu.Unlock()
		return false
	}
	snapshot := cloneHarnesses(s.cfg.Global.AIHarnesses)
	s.mu.Unlock()

	result, changed := harness.Sync(snapshot, harnessLookupFn)
	if !changed {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil {
		return false
	}
	if !harness.Equal(s.cfg.Global.AIHarnesses, snapshot) {
		return false // config replaced while probing; retry next pass
	}
	s.cfg.Global.AIHarnesses = result
	_ = s.saveConfig()
	return true
}

// cloneHarnesses deep-copies a harness list (Args included) so the probe
// can run on it without holding a.mu.
func cloneHarnesses(in []config.AIHarnessEntry) []config.AIHarnessEntry {
	if in == nil {
		return nil
	}
	out := make([]config.AIHarnessEntry, len(in))
	for i, h := range in {
		out[i] = h
		if len(h.Args) > 0 {
			out[i].Args = append([]string(nil), h.Args...)
		}
	}
	return out
}

// detectHarnesses publishes a changed catalog after the host probe finishes.
// It syncs this session's own catalog: the harness task runs only where the
// backend is the local one (a local window, gitbox-server and its daemon).
func (s *localSession) detectHarnesses(ctx context.Context) error {
	s.harnessMu.Lock()
	defer s.harnessMu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	changed := s.syncAIHarnessesLocal()
	s.mu.Lock()
	s.lastHarnessSyncAt = time.Now()
	var list []config.AIHarnessEntry
	if changed && s.cfg != nil {
		list = cloneHarnesses(s.cfg.Global.AIHarnesses)
	}
	s.mu.Unlock()
	if changed && ctx.Err() == nil {
		emit(s.shell.newOperation(), "harnesses:updated", list)
	}
	return ctx.Err()
}

// RefreshAIHarnesses rechecks the host catalog on focus, subject to a cooldown.
func (a *sessionAPI) RefreshAIHarnesses() { a.be().RefreshAIHarnesses() }

func (s *localSession) refreshAIHarnessesLocal() {
	if s.harnessSyncDue() {
		s.goTracked(func() {
			if _, err := s.sessionTasks.runNow(taskHarness); errors.Is(err, errTaskStopped) && s.refreshContext().Err() == nil {
				// A host without a periodic worker (e.g. a backend embedded on its own)
				// can still honor an explicit refresh.
				_ = s.detectHarnesses(s.refreshContext())
			}
		})
	}
}

// harnessSyncDue reports whether the last harness detection is older than
// the focus cooldown.
func (s *localSession) harnessSyncDue() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.lastHarnessSyncAt) >= harnessMinInterval
}

// buildHarnessArgv returns the harness argv: the harness binary followed by
// its args. An empty command returns nil so the profile resolver treats the
// request as a plain launch instead of silently misfiring.
func buildHarnessArgv(command string, args []string) []string {
	if command == "" {
		return nil
	}
	argv := make([]string, 0, 1+len(args))
	argv = append(argv, command)
	argv = append(argv, args...)
	return argv
}

// harnessProfileID picks the Terminal Profile that hosts AI harness launches:
// the launcher's default profile (first visible Default, else first visible),
// so "Open with <harness>" opens in the same terminal as ">_ Open in
// <default profile>". Errors when no profile exists at all.
func (s *localSession) harnessProfileID() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil {
		return "", errors.New("configure a terminal profile first (Settings → Terminals → Manager)")
	}
	p, ok := terminals.DefaultLaunchProfile(s.cfg.Global)
	if !ok {
		return "", errors.New("configure a terminal profile first (Settings → Terminals → Manager)")
	}
	return p.ID, nil
}

// OpenInAIHarness launches the given AI harness in the clone folder inside
// the default Terminal Profile's shell (issue #80). Takes the harness
// command + args directly (rather than looking up by ID) so both
// auto-detected and config-stored entries call the same contract. Errors are
// actionable strings the frontend can surface verbatim.
//
// In a remote window the harness runs on the host, in the folder, through a
// local terminal that runs ssh -t; only a catalog harness runs (#243).
func (a *App) OpenInAIHarness(path string, command string, args []string) error {
	if command == "" {
		return fmt.Errorf("AI harness command is required")
	}
	if a.capabilities().SSHLaunch {
		return a.api(a.activeSession()).openRemoteHarness(path, command, args)
	}
	profileID, err := a.localSession.harnessProfileID()
	if err != nil {
		return err
	}
	return a.localSession.launchProfile(path, profileID, buildHarnessArgv(command, args))
}

// OpenAccountInAIHarness launches the given AI harness in the account's
// parent folder (<global.folder>/<accountKey>) inside the default Terminal
// Profile's shell. Errors out when the account is unknown or the folder is
// missing, matching OpenAccountProfile.
func (a *sessionAPI) OpenAccountInAIHarness(accountKey string, command string, args []string) error {
	if a.capabilities().SSHLaunch {
		if command == "" {
			return fmt.Errorf("AI harness command is required")
		}
		dir, err := a.remoteAccountFolder(accountKey)
		if err != nil {
			return err
		}
		return a.openRemoteHarness(dir, command, args)
	}
	return a.be().OpenAccountInAIHarness(accountKey, command, args)
}

// openAccountInAIHarnessLocal is the local backend's OpenAccountInAIHarness.
func (s *localSession) openAccountInAIHarnessLocal(accountKey string, command string, args []string) error {
	if command == "" {
		return fmt.Errorf("AI harness command is required")
	}
	path, err := s.resolveAccountFolder(accountKey)
	if err != nil {
		return err
	}
	profileID, err := s.harnessProfileID()
	if err != nil {
		return err
	}
	return s.launchProfile(path, profileID, buildHarnessArgv(command, args))
}

// ─── Platform helpers ─────────────────────────────────────────────────────

func isWindows() bool {
	return os.PathSeparator == '\\' || strings.Contains(strings.ToLower(os.Getenv("OS")), "windows")
}

func isDarwin() bool {
	if strings.Contains(strings.ToLower(os.Getenv("OSTYPE")), "darwin") {
		return true
	}
	cmd := exec.Command("uname")
	git.HideWindow(cmd)
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "Darwin"
}

// ─── First run ────────────────────────────────────────────────

// IsFirstRun returns true if no root is configured (fresh install).
func (a *sessionAPI) IsFirstRun() bool { return a.be().IsFirstRun() }

// isFirstRunLocal is the local backend's IsFirstRun.
func (s *localSession) isFirstRunLocal() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.cfg.Global.Roots) == 0
}

// GetConfigLoadError returns a non-empty string if the config file existed but
// failed to parse. The frontend should show this to the user and offer
// Repair / Start fresh / Exit. Returns "" if config loaded successfully or
// didn't exist.
func (a *sessionAPI) GetConfigLoadError() string { return a.be().GetConfigLoadError() }

// getConfigLoadErrorLocal is the local backend's GetConfigLoadError.
func (s *localSession) getConfigLoadErrorLocal() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfgLoadError
}

// AcknowledgeConfigError clears the pending cfgLoadError so the user can
// proceed through onboarding and overwrite the broken file. Called when the
// user chooses "Start fresh" from the corruption modal — the backup taken
// on the next Save preserves the pre-overwrite copy.
func (a *sessionAPI) AcknowledgeConfigError() { a.be().AcknowledgeConfigError() }

// acknowledgeConfigErrorLocal is the local backend's AcknowledgeConfigError.
func (s *localSession) acknowledgeConfigErrorLocal() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfgLoadError = ""
}

// ConfigRepairResult is the frontend-friendly outcome of a RepairConfig call.
// On success, the in-memory config has been replaced with the repaired copy
// and saved back to disk (the existing Save() path writes a dated backup
// first, so the pre-repair file is preserved).
type ConfigRepairResult struct {
	Success bool     `json:"success"`
	Error   string   `json:"error,omitempty"`
	Repairs []string `json:"repairs,omitempty"`
}

// RepairConfig runs LoadWithRepair against the on-disk config, adopts the
// repaired copy into the live App state, and saves it back. Intended as the
// user-confirmed "Auto-repair" action when startup detected cfgLoadError —
// drops dangling references and keeps the rest of the file intact. Use
// RestoreFromBackup instead when the file is unrecoverable and a pre-
// corruption backup is available.
//
// The normal Save() backup sweep covers the pre-repair file, so users who
// regret the repair can roll back manually from ~/.config/gitbox/gitbox-*.json.
func (a *sessionAPI) RepairConfig() ConfigRepairResult { return a.be().RepairConfig() }

// repairConfigLocal is the local backend's RepairConfig.
func (s *localSession) repairConfigLocal() ConfigRepairResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shell.isReadOnly() {
		return ConfigRepairResult{Success: false, Error: userMsg(s.saveRefused())}
	}

	cfg, repairs, base, err := config.LoadRevision(s.cfgPath, true)
	if err != nil {
		return ConfigRepairResult{Success: false, Error: userMsg(err)}
	}
	if err := s.saveReplacement(cfg, base); err != nil {
		return ConfigRepairResult{Success: false, Error: userMsg(err)}
	}

	details := make([]string, 0, len(repairs))
	for _, r := range repairs {
		details = append(details, r.Detail)
	}
	return ConfigRepairResult{Success: true, Repairs: details}
}

// ConfigBackupInfo describes one dated backup beside the active gitbox.json.
// Timestamp is RFC3339 parsed from the filename (empty if the filename
// doesn't match the Save() naming pattern).
type ConfigBackupInfo struct {
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	Timestamp string `json:"timestamp"`
	SizeBytes int64  `json:"size_bytes"`
}

// ListConfigBackups returns the dated backup files beside gitbox.json,
// newest first, including numbered same-second snapshots from Save.
// Safe to call while the config
// is unloaded — reads only filesystem state.
func (a *sessionAPI) ListConfigBackups() []ConfigBackupInfo { return a.be().ListConfigBackups() }

// listConfigBackupsLocal is the local backend's ListConfigBackups.
// listedBackup reports whether path is one of the backups of cfgPath,
// matched by name in the config folder.
func listedBackup(cfgPath, path string) bool {
	backups, err := config.ListBackups(cfgPath)
	if err != nil {
		return false
	}
	for _, b := range backups {
		if filepath.Base(b.Path) == filepath.Base(path) && filepath.Dir(b.Path) == filepath.Dir(path) {
			return true
		}
	}
	return false
}

func (s *localSession) listConfigBackupsLocal() []ConfigBackupInfo {
	s.mu.Lock()
	cfgPath := s.cfgPath
	s.mu.Unlock()

	backups, err := config.ListBackups(cfgPath)
	if err != nil {
		return []ConfigBackupInfo{}
	}
	infos := make([]ConfigBackupInfo, 0, len(backups))
	for _, backup := range backups {
		fi, err := os.Stat(backup.Path)
		if err != nil || fi.IsDir() {
			continue
		}
		infos = append(infos, ConfigBackupInfo{
			Path:      backup.Path,
			Filename:  filepath.Base(backup.Path),
			Timestamp: backup.Timestamp.Format(time.RFC3339),
			SizeBytes: fi.Size(),
		})
	}
	return infos
}

// RestoreFromBackup replaces the active gitbox.json with the selected
// backup. Validates the backup loads cleanly first so we never overwrite
// with another broken file. The current (broken) file is snapshot-backed
// up by config.Save's backupBeforeSave pass, so the user can still roll
// back a wrong restore manually.
//
// The backup path must live in the same directory as gitbox.json; any
// other path is rejected to prevent a rogue frontend from pointing at an
// arbitrary file.
func (a *sessionAPI) RestoreFromBackup(backupPath string) ConfigRepairResult {
	return a.be().RestoreFromBackup(backupPath)
}

// restoreFromBackupLocal is the local backend's RestoreFromBackup.
func (s *localSession) restoreFromBackupLocal(backupPath string) ConfigRepairResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfgDir := filepath.Dir(s.cfgPath)
	absBackup, err := filepath.Abs(backupPath)
	if err != nil {
		return ConfigRepairResult{Success: false, Error: userText(fmt.Sprintf("resolving backup path: %v", err))}
	}
	if filepath.Dir(absBackup) != cfgDir {
		return ConfigRepairResult{Success: false, Error: fmt.Sprintf("backup must live under %s", cfgDir)}
	}
	if absBackup == s.cfgPath {
		return ConfigRepairResult{Success: false, Error: "cannot restore the active config onto itself"}
	}
	// Only a file the backup list names is restored (#241).
	if !listedBackup(s.cfgPath, absBackup) {
		return ConfigRepairResult{Success: false, Error: "that file is not one of the config backups"}
	}

	// Strict-validate the backup. Refuse to adopt another broken file.
	cfg, err := config.Load(absBackup)
	if err != nil {
		return ConfigRepairResult{Success: false, Error: fmt.Sprintf("backup %s is also invalid: %v", filepath.Base(absBackup), err)}
	}

	if err := s.saveReplacement(cfg, s.cfgBase); err != nil {
		return ConfigRepairResult{Success: false, Error: userMsg(err)}
	}

	return ConfigRepairResult{
		Success: true,
		Repairs: []string{fmt.Sprintf("Restored from %s", filepath.Base(absBackup))},
	}
}

// saveReplacement adopts a repair or restore only once the file it replaces
// has been checked and the replacement written. Caller holds s.mu.
func (s *localSession) saveReplacement(cfg *config.Config, base config.FileRevision) error {
	next, err := base.Save(cfg, s.cfgPath, func(disk *config.Config) error {
		if disk != nil {
			config.PreserveClientPrefs(cfg, disk)
		}
		return nil
	})
	if err != nil {
		if isConfigChanged(err) {
			s.reloadAfterConflict()
		}
		return err
	}
	s.refreshPRConfigLocked(cfg)
	s.setRevision(next)
	s.cfg, s.cfgLoaded, s.cfgLoadError = cfg, true, ""
	return nil
}

// GetPeriodicSync returns the periodic sync interval of the session the
// window shows: its own, or the general one when it has none (#385).
//
// The window owns the interval even when its fleet lives on another host.
func (a *sessionAPI) GetPeriodicSync() string {
	p := a.clientPrefs().Get()
	return p.PeriodicSyncFor(a.alias())
}

// getPeriodicSyncLocal is the local backend's GetPeriodicSync.
func (s *localSession) getPeriodicSyncLocal() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Global.PeriodicSync == "" {
		return "off"
	}
	return s.cfg.Global.PeriodicSync
}

const (
	uiModeSimple   = "simple"
	uiModeAdvanced = "advanced"
)

// GetUIMode returns the GUI experience, "simple" or "advanced". An unset
// mode (configs from before the setting) reads as advanced.
func (a *App) GetUIMode() string {
	if a.clientPrefs().Get().UIMode == uiModeSimple {
		return uiModeSimple
	}
	return uiModeAdvanced
}

// SetUIMode saves the GUI experience.
func (a *App) SetUIMode(mode string) error {
	if mode != uiModeSimple && mode != uiModeAdvanced {
		return fmt.Errorf("invalid UI mode: %s", mode)
	}
	return a.clientPrefs().Update(func(p *config.ClientPrefs) { p.UIMode = mode })
}

// SetShowPullPlan saves the session's choice: "on", "off", or "auto" to
// follow the mode. Other sessions and the general value keep theirs (#385).
func (a *App) SetShowPullPlan(choice string) error {
	switch choice {
	case "auto", "on", "off":
	default:
		return fmt.Errorf("invalid pull plan preference")
	}
	return a.api(a.activeSession()).updateSessionPrefs(func(s *config.SessionPrefs) { s.ShowPullPlan = choice })
}

// updateSessionPrefs changes the own preferences of the API's session
// (#385) and saves them.
func (a *sessionAPI) updateSessionPrefs(change func(*config.SessionPrefs)) error {
	alias := a.alias()
	found := true
	err := a.clientPrefs().Update(func(p *config.ClientPrefs) {
		found = p.UpdateSession(alias, change)
	})
	if err == nil && !found {
		return fmt.Errorf("no remote named %s is configured", alias)
	}
	return err
}

// SetTheme saves the GUI colour theme: "system", "light" or "dark".
// "system" is stored as an empty value, so the app follows the OS.
func (a *App) SetTheme(choice string) error {
	switch choice {
	case "system":
		choice = ""
	case "light", "dark":
	default:
		return fmt.Errorf("invalid theme: %s", choice)
	}
	return a.clientPrefs().Update(func(p *config.ClientPrefs) { p.Theme = choice })
}

// GetLanguage returns the configured human-facing UI language.
func (a *App) GetLanguage() string {
	return i18n.Normalize(a.clientPrefs().Get().Language)
}

// SetLanguage saves the human-facing UI language to config.
func (a *App) SetLanguage(lang string) error {
	lang = i18n.Normalize(lang)
	return a.clientPrefs().Update(func(p *config.ClientPrefs) { p.Language = lang })
}

// getCollapsedLocal is the local backend's GetCollapsed.
func (s *localSession) getCollapsedLocal() config.CollapsedState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil || s.cfg.Global.Collapsed == nil {
		return config.CollapsedState{}
	}
	return *s.cfg.Global.Collapsed
}

// SetCollapsed saves the folded account groups ("source") and parent clones
// ("source/repo"). Save prunes keys that no longer exist.
// The sidebar rail goes to the client preferences, and only when it changed;
// the backend stores the rest and ignores it.
func (a *sessionAPI) SetCollapsed(state config.CollapsedState) error {
	// The rail is the session's own once it changes; until then the
	// session follows the general value (#385).
	p := a.clientPrefs().Get()
	if p.SidebarCollapsedFor(a.alias()) != state.Sidebar {
		folded := state.Sidebar
		if err := a.updateSessionPrefs(func(s *config.SessionPrefs) { s.SidebarCollapsed = &folded }); err != nil {
			return err
		}
	}
	if !a.capabilities().SavesLayout {
		// A remote session saves the host half (sources, repos) on the host
		// from P5; until then it lives in this window only.
		return nil
	}
	return a.be().SetCollapsed(state)
}

// setCollapsedLocal is the local backend's SetCollapsed.
func (s *localSession) setCollapsedLocal(state config.CollapsedState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	// Folding is pure layout. Apply it once more against the new accounts
	// after an external domain change; pruning drops obsolete keys.
	save := func() error {
		state.Sidebar = s.cfg.Global.Collapsed != nil && s.cfg.Global.Collapsed.Sidebar
		s.cfg.Global.Collapsed = &state
		return s.saveConfig()
	}
	err := save()
	if changed, ok := errors.AsType[*config.ChangedError](err); ok && !changed.Locked && s.cfgLoaded {
		return save()
	}
	return err
}

// SetPeriodicSync saves the periodic sync interval of the session the
// window shows. Other sessions and the general value keep theirs (#385).
func (a *sessionAPI) SetPeriodicSync(interval string) error {
	if !validPeriodicSync(interval) {
		return fmt.Errorf("invalid periodic sync interval: %s", interval)
	}
	err := a.updateSessionPrefs(func(s *config.SessionPrefs) { s.PeriodicSync = interval })
	a.shell.syncTaskInterval()
	return err
}

func validPeriodicSync(interval string) bool { return config.ValidPeriodicSync(interval) }

// setPeriodicSyncLocal is the local backend's SetPeriodicSync.
func (s *localSession) setPeriodicSyncLocal(interval string) error {
	if !validPeriodicSync(interval) {
		return fmt.Errorf("invalid periodic sync interval: %s", interval)
	}
	if interval == "off" {
		interval = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.savePrefs(func(p *config.ClientPrefs) error {
		p.PeriodicSync = interval
		return nil
	})
}

// ─── Status ───────────────────────────────────────────────────

// StatusResult is the frontend-friendly repo status.
type StatusResult struct {
	Source       string      `json:"source"`
	Repo         string      `json:"repo"`
	Account      string      `json:"account"`
	Path         string      `json:"path"`
	State        string      `json:"state"`
	Ahead        int         `json:"ahead"`
	Behind       int         `json:"behind"`
	Modified     int         `json:"modified"`
	Untracked    int         `json:"untracked"`
	Conflicts    int         `json:"conflicts"`
	Error        string      `json:"error,omitempty"`
	Problem      *ProblemDTO `json:"problem,omitempty"`
	Branch       string      `json:"branch,omitempty"`
	IsDefault    *bool       `json:"isDefault,omitempty"`
	CheckedAt    string      `json:"checkedAt,omitempty"`
	sweepStarted time.Time
	pullEvidence status.PullEvidence
}

func toStatusResult(rs status.RepoStatus) StatusResult {
	var isDefault *bool
	if rs.DefaultKnown {
		isDefault = &rs.IsDefault
	}
	return StatusResult{
		Source:       rs.Source,
		Repo:         rs.Repo,
		Account:      rs.Account,
		Path:         rs.Path,
		State:        rs.State.String(),
		Ahead:        rs.Ahead,
		Behind:       rs.Behind,
		Modified:     rs.Modified,
		Untracked:    rs.Untracked,
		Conflicts:    rs.Conflicts,
		Error:        userText(rs.ErrorMsg),
		Problem:      problem(rs.Failure),
		Branch:       rs.Branch,
		IsDefault:    isDefault,
		pullEvidence: rs.Pull,
	}
}

// ─── Clone ────────────────────────────────────────────────────

// CloneRepo clones a single repo. Emits clone:progress and clone:done events.
// A non-empty root is the root the person picked: the repo clones there and
// its account remembers it for the next clone (#149).
func (a *sessionAPI) CloneRepo(sourceKey, repoKey, root string) {
	a.be().CloneRepo(sourceKey, repoKey, root)
}

// cloneRepoLocal is the local backend's CloneRepo: the clone runs in the
// background until the app closes.
func (s *localSession) cloneRepoLocal(sourceKey, repoKey, root string) {
	s.goTracked(func() { s.cloneRepoRun(s.refreshContext(), sourceKey, repoKey, root) })
}

// cloneRepoRun clones one repo and emits clone:progress and clone:done. It
// stops when ctx is cancelled, and git with it. What git leaves behind is
// never removed (#161): a clone git is asked to stop removes its own
// folder, and one killed outright leaves a folder that Reconcile reports as
// incomplete. Its origin is already the token-free URL the plan cloned
// from, so nothing needs resetting.
func (s *localSession) cloneRepoRun(ctx context.Context, sourceKey, repoKey, root string) {
	s.cloneRepoForRun(ctx, sourceKey, repoKey, root, nil, "", false)
}

func (s *localSession) cloneRepoForRun(ctx context.Context, sourceKey, repoKey, root string, expected *config.Config, run string, confirmed bool) bool {
	op := s.shell.newOperation()
	started := time.Now()
	var err error
	var plan ops.ClonePlan
	var queueDepth *int
	defer func() { s.shell.recordActivity(diag.Clone, started, time.Now(), queueDepth, plan.Dest, err) }()
	if root != "" {
		_, err = hostPath(root)
	}
	s.mu.Lock()
	if expected != nil {
		if !s.sameRefreshRepoLocked(expected, sourceKey, repoKey) {
			err = errCloneSettingsChanged
		} else {
			repo := expected.Sources[sourceKey].Repos[repoKey]
			path := status.RepoPath(expected, sourceKey, repoKey, repo)
			if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) ||
				status.RepoRootOffline(expected, sourceKey, repo) {
				err = errPullPlanChanged
			}
		}
	}
	if err == nil && root != "" {
		var changed bool
		changed, err = s.cfg.PlaceRepoChecked(sourceKey, repoKey, root)
		if changed && err == nil {
			err = s.saveConfig()
		}
	}
	var cfg *config.Config
	if err == nil {
		plan, err = ops.PlanClone(s.cfg, sourceKey, repoKey)
		if err == nil {
			cfg = s.refreshConfigLocked()
		}
	}
	account := s.cfg.Accounts[s.cfg.Sources[sourceKey].Account]
	op = op.atRevision(s.configRevision)
	s.mu.Unlock()
	if err != nil {
		if confirmed && (errors.Is(err, errCloneSettingsChanged) || errors.Is(err, errPullPlanChanged)) {
			emit(op, "clone:done", cloneDoneDTO{Run: run, Source: sourceKey, Repo: repoKey, Skipped: true})
			return true
		}
		emit(op, "clone:done", cloneDoneDTO{Run: run, Source: sourceKey, Repo: repoKey, Error: userMsg(err)})
		return false
	}
	emit(op, "clone:start", repoRunDTO{Run: run, Source: sourceKey, Repo: repoKey})
	// A clone does not start against a server that does not answer.
	addr := serverAddr(account)
	if !s.reachable(ctx, addr) {
		err = errServerUnreachable
		errorText, code, host := unreachableDetails(addr)
		emit(op, "clone:done", cloneDoneDTO{Run: run, Source: sourceKey, Repo: repoKey, Error: errorText, Code: code, Host: host, Skipped: true})
		return false
	}

	// The git transfer runs without the config lock.
	var release func()
	if run != "" {
		var depth int
		release, depth, err = s.fetches.acquireFor(ctx, cfg, account)
		queueDepth = &depth
	}
	if err == nil {
		err = s.transferClone(ctx, cfg, sourceKey, repoKey, plan, confirmed, func(p git.CloneProgress) {
			emit(op, "clone:progress", cloneProgressDTO{Run: run, Source: sourceKey, Repo: repoKey, Phase: p.Phase, Percent: p.Percent})
		})
	}
	if release != nil {
		release()
	}

	if confirmed && (errors.Is(err, errCloneSettingsChanged) || errors.Is(err, errPullPlanChanged)) {
		op = s.currentRepoOperation(op, cfg, sourceKey, repoKey)
		emit(op, "clone:done", cloneDoneDTO{Run: run, Source: sourceKey, Repo: repoKey, Skipped: true})
		return true
	}

	// "path" lets the frontend fill repoStates[key].path for rows cloned
	// in-session (create-repo, Bring Local). Until the next full status
	// refresh the row otherwise has no path and every path-based kebab
	// action silently no-ops (#79).
	result := cloneDoneDTO{Run: run, Source: sourceKey, Repo: repoKey, Path: plan.Dest}
	if err != nil {
		result.Error = userMsg(failedCloneError(plan.Dest, err))
		result.Code = toUserError(err).Code
	} else {
		// heal.RepoContext sets user.name/user.email, normalizes the origin
		// URL, and configures per-repo credential isolation. Warnings are
		// returned instead of panicking so a partial heal (e.g. token
		// file missing) still reports clone success.
		report, current := s.repairClone(cfg, sourceKey, repoKey)
		if !current {
			report.Warnings = []string{"Repository settings changed before clone repair"}
		}
		if len(report.Warnings) > 0 {
			result.Warnings = report.Warnings
		}
		if len(report.Fixed) > 0 {
			result.Fixes = report.Fixed
		}
	}
	op = s.currentRepoOperation(op, cfg, sourceKey, repoKey)
	emit(op, "clone:done", result)
	if err == nil {
		s.publishCompletionStatus(ctx, op, cfg, sourceKey, repoKey, plan.Dest)
	}
	return false
}

// Protect the destination only during the transfer; repair acquires the
// same gate separately. A queued clone rechecks that it is still tracked.
func (s *localSession) transferClone(ctx context.Context, cfg *config.Config, source, repo string, plan ops.ClonePlan, confirmed bool, progress func(git.CloneProgress)) error {
	unlock, err := s.lockClonePath(ctx, plan.Dest)
	if err != nil {
		return err
	}
	defer unlock()
	if !s.sameRefreshRepo(cfg, source, repo) {
		return errCloneSettingsChanged
	}
	if confirmed {
		item := cfg.Sources[source].Repos[repo]
		if _, err := os.Lstat(plan.Dest); !errors.Is(err, os.ErrNotExist) || status.RepoRootOffline(cfg, source, item) {
			return errPullPlanChanged
		}
	}
	return plan.Run(ctx, progress)
}

// failedCloneError reports a remaining destination without changing it. A path
// absent before cloning could belong to another process by the time Git fails.
func failedCloneError(dest string, cloneErr error) error {
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%w; clone destination remains at %s", cloneErr, dest)
	}
	return cloneErr
}

// ─── Pull ─────────────────────────────────────────────────────

// PullRepo pulls a single repo. Emits pull:done event.
func (a *sessionAPI) PullRepo(sourceKey, repoKey string) { a.be().PullRepo(sourceKey, repoKey) }

// PullAll updates eligible clones, then downloads configured missing clones.
func (a *sessionAPI) PullAll(run, planID string) { a.be().PullAll(run, planID) }

// PreviewPullAll summarizes the cached status without touching the checkouts.
func (a *sessionAPI) PreviewPullAll() (PullPlanDTO, error) { return a.be().PreviewPullAll() }

// RepoDetail holds human-readable status information for a single repo.
type RepoDetail struct {
	Branch          string               `json:"branch"`
	Ahead           int                  `json:"ahead"`
	Behind          int                  `json:"behind"`
	Changed         []git.FileChange     `json:"changed"`
	Untracked       []string             `json:"untracked"`
	Incoming        []git.IncomingCommit `json:"incoming"`
	Problem         *ProblemDTO          `json:"problem,omitempty"`
	IncomingProblem *ProblemDTO          `json:"incomingProblem,omitempty"`
	IncomingError   string               `json:"incomingError,omitempty"`
	Error           string               `json:"error,omitempty"`
	UpstreamGone    bool                 `json:"upstreamGone,omitempty"`
	UpstreamError   string               `json:"upstreamError,omitempty"`
}

// GetRepoDetail returns local files, incoming commits and the latest upstream flag.
// I share the bounded background probe without delaying expanded details.
func (a *sessionAPI) GetRepoDetail(sourceKey, repoKey string) RepoDetail {
	return a.be().GetRepoDetail(sourceKey, repoKey)
}

// getRepoDetailLocal is the local backend's GetRepoDetail.
func (s *localSession) getRepoDetailLocal(sourceKey, repoKey string) RepoDetail {
	s.mu.Lock()
	src, ok := s.cfg.Sources[sourceKey]
	if !ok {
		s.mu.Unlock()
		return RepoDetail{Error: fmt.Sprintf("source %q not found", sourceKey)}
	}
	repo, ok := src.Repos[repoKey]
	if !ok {
		s.mu.Unlock()
		return RepoDetail{Error: fmt.Sprintf("repo %q not found", repoKey)}
	}
	path := status.RepoPath(s.cfg, sourceKey, repoKey, repo)
	s.mu.Unlock()

	// I show local details immediately and share the bounded background probe.
	s.probeUpstreamExistenceAsync()
	s.mu.Lock()
	goneFlag := s.upstreamGone[sourceKey+"/"+repoKey]
	s.mu.Unlock()

	branch, ahead, behind, changed, untracked, err := git.DetailedStatus(path)
	if err != nil {
		return RepoDetail{
			Error:        userMsg(err),
			Problem:      problem(err),
			UpstreamGone: goneFlag,
		}
	}
	detail := RepoDetail{
		Branch:       branch,
		Ahead:        ahead,
		Behind:       behind,
		Changed:      changed,
		Untracked:    untracked,
		UpstreamGone: goneFlag,
	}
	if behind > 0 {
		detail.Incoming, err = git.IncomingCommits(path)
		if err != nil {
			detail.IncomingError = userMsg(err)
			detail.IncomingProblem = problem(err)
		}
	}
	return detail
}

// FetchRepo runs git fetch on a single repo and emits fetch:done + refreshes status.
func (a *sessionAPI) FetchRepo(sourceKey, repoKey string) { a.be().FetchRepo(sourceKey, repoKey) }

// fetchRepoLocal is the local backend's FetchRepo.
func (s *localSession) fetchRepoLocal(sourceKey, repoKey string) {
	s.refreshMu.Lock()
	if s.refreshClosed {
		s.refreshMu.Unlock()
		return
	}
	s.refreshWG.Go(func() {
		cfg, revision := s.refreshSnapshot()
		_ = s.fetchOne(cfg, revision, sourceKey, repoKey, nil)
		s.refreshStatusLocal()
	})
	s.refreshMu.Unlock()
}

// ─── Account CRUD ─────────────────────────────────────────────

// AddAccountRequest is the frontend payload for creating an account.
type AddAccountRequest struct {
	Key            string `json:"key"`
	Provider       string `json:"provider"`
	URL            string `json:"url"`
	Username       string `json:"username"`
	Name           string `json:"name"`
	Email          string `json:"email"`
	CredentialType string `json:"credentialType"`
}

// SuggestAccountKey returns an unused account key such as "github-alice"
// for the guided setup, which never asks for one.
func (a *sessionAPI) SuggestAccountKey(provider, username string) string {
	return a.be().SuggestAccountKey(provider, username)
}

// suggestAccountKeyLocal is the local backend's SuggestAccountKey.
func (s *localSession) suggestAccountKeyLocal(provider, username string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ops.SuggestAccountKey(s.cfg, provider, username)
}

// DiscardAccount removes a just-added account (no repos yet) from the config
// so the guided setup can start over. It never touches the disk.
func (a *sessionAPI) DiscardAccount(accountKey string) error {
	return a.be().DiscardAccount(accountKey)
}

// discardAccountLocal is the local backend's DiscardAccount.
func (s *localSession) discardAccountLocal(accountKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ops.DiscardAccount(s.cfg, accountKey); err != nil {
		return err
	}
	s.bumpCredentialRevisionLocked(accountKey)
	s.forgetPRAccountLocked(accountKey)
	return s.saveConfig()
}

// AddAccount creates a new account and a matching source, then saves.
// Populates the credential sub-objects (GCM/SSH/Token) based on credential type.
func (a *sessionAPI) AddAccount(req AddAccountRequest) error { return a.be().AddAccount(req) }

// addAccountLocal is the local backend's AddAccount.
func (s *localSession) addAccountLocal(req AddAccountRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	acct := config.Account{
		Provider:              req.Provider,
		URL:                   req.URL,
		Username:              req.Username,
		Name:                  req.Name,
		Email:                 req.Email,
		DefaultCredentialType: req.CredentialType,
	}
	if err := ops.AddAccount(s.cfg, req.Key, acct); err != nil {
		return err
	}
	return s.saveConfig()
}

// UpdateAccountRequest is the frontend payload for editing an account.
type UpdateAccountRequest struct {
	Key      string `json:"key"`
	Provider string `json:"provider"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	// FetchConcurrency is the account's fetch_concurrency: 0 keeps the
	// default, otherwise 1 to fetchAllConcurrency.
	FetchConcurrency int `json:"fetchConcurrency,omitempty"`
}

// errFetchConcurrency refuses a fetch limit outside 0..fetchAllConcurrency.
var errFetchConcurrency = fmt.Errorf("fetch concurrency must be between 1 and %d", fetchAllConcurrency)

// UpdateAccount updates the editable fields of an existing account and saves.
func (a *sessionAPI) UpdateAccount(req UpdateAccountRequest) error { return a.be().UpdateAccount(req) }

// updateAccountLocal is the local backend's UpdateAccount.
func (s *localSession) updateAccountLocal(req UpdateAccountRequest) error {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(req.Key)
	defer s.invalidateCredential(req.Key)
	s.mu.Lock()

	acct, ok := s.cfg.Accounts[req.Key]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("account %q not found", req.Key)
	}

	if acct.CredentialTransition != nil {
		s.mu.Unlock()
		return ops.ErrCredentialTransitionPending
	}

	if req.Provider != "" {
		acct.Provider = req.Provider
	}
	acct.URL = req.URL
	acct.Username = req.Username
	acct.Name = req.Name
	acct.Email = req.Email
	if req.FetchConcurrency < 0 || req.FetchConcurrency > fetchAllConcurrency {
		s.mu.Unlock()
		return errFetchConcurrency
	}
	acct.FetchConcurrency = req.FetchConcurrency

	if err := s.cfg.UpdateAccount(req.Key, acct); err != nil {
		s.mu.Unlock()
		return err
	}
	if err := s.saveConfig(); err != nil {
		s.mu.Unlock()
		return err
	}

	// Bring existing clones in line: identity, origin URL, credential config.
	s.mu.Unlock()
	s.reconfigureClones(req.Key)
	return nil
}

// RenameAccount changes an account's key and preserves its clone paths.
func (a *sessionAPI) RenameAccount(oldKey, newKey string) (ops.StepReport, error) {
	return a.be().RenameAccount(oldKey, newKey)
}

// ─── Identity ────────────────────────────────────────────────

// CheckGlobalIdentity returns whether ~/.gitconfig has user.name/user.email.
func (a *sessionAPI) CheckGlobalIdentity() identity.GlobalIdentityStatus {
	return a.be().CheckGlobalIdentity()
}

// checkGlobalIdentityLocal is the local backend's CheckGlobalIdentity.
func (s *localSession) checkGlobalIdentityLocal() identity.GlobalIdentityStatus {
	return identity.CheckGlobalIdentity()
}

// RemoveGlobalIdentity removes user.name/user.email from ~/.gitconfig.
func (a *sessionAPI) RemoveGlobalIdentity() error { return a.be().RemoveGlobalIdentity() }

// removeGlobalIdentityLocal is the local backend's RemoveGlobalIdentity.
func (s *localSession) removeGlobalIdentityLocal() error {
	return identity.RemoveGlobalIdentity()
}

// IsGlobalGCMConfigNeeded reports whether the "Global gitconfig" warning
// should be evaluated at all — true when at least one account uses GCM.
// Frontends gate the banner render on this so pure SSH/token users never
// see it.
func (a *sessionAPI) IsGlobalGCMConfigNeeded() bool { return a.be().IsGlobalGCMConfigNeeded() }

// isGlobalGCMConfigNeededLocal is the local backend's IsGlobalGCMConfigNeeded.
func (s *localSession) isGlobalGCMConfigNeededLocal() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return credential.IsGlobalGCMConfigNeeded(s.cfg)
}

// CheckGlobalGCMConfig returns the current state of ~/.gitconfig vs. what
// gitbox expects for GCM-backed fills (credential.helper,
// credential.credentialStore). The frontend surfaces a yellow warning
// banner whenever NeedsFix is true AND IsGlobalGCMConfigNeeded() is true.
func (a *sessionAPI) CheckGlobalGCMConfig() credential.GlobalGCMConfigStatus {
	return a.be().CheckGlobalGCMConfig()
}

// checkGlobalGCMConfigLocal is the local backend's CheckGlobalGCMConfig.
func (s *localSession) checkGlobalGCMConfigLocal() credential.GlobalGCMConfigStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return credential.CheckGlobalGCMConfig(s.cfg)
}

// FixGlobalGCMConfig writes the expected credential.helper and
// credential.credentialStore to ~/.gitconfig and backfills OS defaults
// into gitbox.json when the persisted config predates them.
func (a *sessionAPI) FixGlobalGCMConfig() error { return a.be().FixGlobalGCMConfig() }

// fixGlobalGCMConfigLocal is the local backend's FixGlobalGCMConfig.
func (s *localSession) fixGlobalGCMConfigLocal() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fixGlobalGCMConfigLocked()
}

// fixGlobalGCMConfigLocked repairs the global gitconfig for GCM and saves
// the defaults it backfilled into the config (#173). The backfill is saved
// even when the gitconfig write fails, so a retry succeeds; a refused save
// takes the backfill back out. Caller holds s.mu.
func (s *localSession) fixGlobalGCMConfigLocked() error {
	prev := s.cfg.Global.CredentialGCM
	changed, err := credential.FixGlobalGCMConfig(s.cfg)
	if changed {
		if serr := s.saveConfig(); serr != nil {
			if !isConfigChanged(serr) {
				// A conflict already reloaded the file; anything else
				// takes the backfill back out.
				s.cfg.Global.CredentialGCM = prev
			}
			if err == nil {
				err = serr
			}
		}
	}
	return err
}

// ─── Global Gitignore ────────────────────────────────────────

// CheckGlobalGitignore reports whether the recommended global gitignore
// block is installed and core.excludesfile is set. The frontend calls
// this on startup so it can surface a notification when
// status.NeedsAction is true.
func (a *sessionAPI) CheckGlobalGitignore() (gitignore.Status, error) {
	return a.be().CheckGlobalGitignore()
}

// checkGlobalGitignoreLocal is the local backend's CheckGlobalGitignore.
func (s *localSession) checkGlobalGitignoreLocal() (gitignore.Status, error) {
	return gitignore.Check()
}

// InstallGlobalGitignore installs or refreshes the recommended block in
// ~/.gitignore_global, creating a timestamped backup of any existing
// file and pointing core.excludesfile at it. Idempotent: when the block
// is already up to date and the config key is already set, this is a
// no-op (no rewrite, no backup).
func (a *sessionAPI) InstallGlobalGitignore() (gitignore.InstallResult, error) {
	return a.be().InstallGlobalGitignore()
}

// installGlobalGitignoreLocal is the local backend's InstallGlobalGitignore.
func (s *localSession) installGlobalGitignoreLocal() (gitignore.InstallResult, error) {
	return gitignore.Install()
}

// recommendedGlobalGitignoreBodyLocal is the local backend's RecommendedGlobalGitignoreBody.
func (s *localSession) recommendedGlobalGitignoreBodyLocal() string {
	return gitignore.RecommendedBody()
}

// GetCheckGlobalGitignore returns the user's preference for whether
// the GUI runs an automatic startup check of ~/.gitignore_global.
// Defaults to true when the field is missing from gitbox.json.
func (a *sessionAPI) GetCheckGlobalGitignore() bool { return a.be().GetCheckGlobalGitignore() }

// getCheckGlobalGitignoreLocal is the local backend's GetCheckGlobalGitignore.
func (s *localSession) getCheckGlobalGitignoreLocal() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Global.ShouldCheckGlobalGitignore()
}

// SetCheckGlobalGitignore persists the user's preference into the
// global section of gitbox.json. The setting only gates the automatic
// startup check; an explicit Install click always runs.
func (a *sessionAPI) SetCheckGlobalGitignore(enabled bool) error {
	return a.be().SetCheckGlobalGitignore(enabled)
}

// setCheckGlobalGitignoreLocal is the local backend's SetCheckGlobalGitignore.
func (s *localSession) setCheckGlobalGitignoreLocal(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := enabled
	s.cfg.Global.CheckGlobalGitignore = &v
	return s.saveConfig()
}

// ─── Autostart ───────────────────────────────────────────────

// GetAutostart returns whether the app is set to run at OS login.
func (a *App) GetAutostart() (bool, error) {
	return autostartEnabled()
}

// SetAutostart enables or disables run-at-login for the app.
func (a *App) SetAutostart(enable bool) error {
	return autostartSet(enable)
}

// ─── Credential Setup ─────────────────────────────────────────

// CredentialSetupResult is the outcome of a credential setup step.
type CredentialSetupResult struct {
	OK           bool   `json:"ok"`
	Message      string `json:"message"`
	NeedsPAT     bool   `json:"needsPAT,omitempty"`     // true when SSH works but discovery needs a PAT
	SSHPublicKey string `json:"sshPublicKey,omitempty"` // public key to copy (SSH setup)
	SSHAddURL    string `json:"sshAddURL,omitempty"`    // provider URL to add key (SSH setup)
	SSHVerified  bool   `json:"sshVerified,omitempty"`  // true when SSH connection test passed
	// Findings are what the credential audit reports right after a token is
	// stored (#242): a file or folder others can read. Paths and problems
	// only, never the file's contents.
	Findings []credential.Finding `json:"findings,omitempty"`
}

// gcmSignInTimeout bounds the interactive GCM sign-in: long enough to type a
// password or finish a browser flow, short enough that a GCM waiting on a
// prompt nobody can see never hangs the GUI. A var so tests can shorten it.
var gcmSignInTimeout = 5 * time.Minute

// gcmSignInEnv is the environment for the interactive sign-in. GitboxApp has
// no visible console, so a terminal prompt from GCM or git waits forever on a
// hidden one. Per-user variables such as GCM_GUI_PROMPT=false or
// GCM_INTERACTIVE=never cause exactly that, so the sign-in forces GCM's own
// windows and turns git's terminal fallback off. Later entries win, so these
// override the inherited values. git.Environ keeps the Homebrew PATH on macOS.
func gcmSignInEnv() []string {
	return append(git.Environ(),
		"GCM_GUI_PROMPT=true",
		"GCM_INTERACTIVE=always",
		"GIT_TERMINAL_PROMPT=0",
	)
}

// gcmSignInTimeoutMessage explains a sign-in that never finished, naming any
// GCM_* variables in the environment because they are the usual cause.
func gcmSignInTimeoutMessage(username, host string) string {
	msg := fmt.Sprintf("GCM sign-in for %s@%s did not finish within %s, so gitbox stopped waiting. Close any open GCM window and try again.",
		username, host, gcmSignInTimeout)
	var vars []string
	for _, kv := range os.Environ() {
		if name, _, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(strings.ToUpper(name), "GCM_") {
			vars = append(vars, name)
		}
	}
	if len(vars) > 0 {
		sort.Strings(vars)
		msg += " Your environment sets " + strings.Join(vars, ", ") + ", which changes how GCM behaves; see Troubleshooting in docs/credentials.md."
	}
	return msg
}

// CredentialSetupGCM triggers GCM browser authentication for an account.
func (a *sessionAPI) CredentialSetupGCM(accountKey string) CredentialSetupResult {
	return a.be().CredentialSetupGCM(accountKey)
}

// credentialSetupGCMLocal is the local backend's CredentialSetupGCM.
func (s *localSession) credentialSetupGCMLocal(accountKey string) CredentialSetupResult {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(accountKey)
	defer s.invalidateCredential(accountKey)
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()

	if !ok {
		return CredentialSetupResult{OK: false, Message: "Account not found"}
	}
	if acct.CredentialTransition != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(ops.ErrCredentialTransitionPending)}
	}

	// Ensure global git config has the GCM credential sections BEFORE
	// any fill/approve — git needs to know the credential helper to store it.
	// FixGlobalGCMConfig also backfills OS defaults into gitbox.json when the
	// config predates onboarding — belt-and-braces for users who dismissed
	// the top-level "Global gitconfig needs fixing" banner.
	s.mu.Lock()
	fixErr := s.fixGlobalGCMConfigLocked()
	s.mu.Unlock()
	if fixErr != nil {
		return CredentialSetupResult{OK: false, Message: userText(fmt.Sprintf("Failed to repair global gitconfig: %v", fixErr))}
	}

	realUsername, err := signInGCM(acct, nil)
	if err != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(err)}
	}
	if realUsername != acct.Username {
		_, err := s.commitConfig(func(cfg *config.Config) error {
			cur := cfg.Accounts[accountKey]
			cur.Username = realUsername
			return cfg.UpdateAccount(accountKey, cur)
		})
		if err != nil {
			return CredentialSetupResult{OK: false, Message: userMsg(err)}
		}
	}
	// Reconfigure existing clones to use the current credential type.
	n := s.reconfigureClones(accountKey)
	msg := fmt.Sprintf("GCM credential stored for %s@%s", realUsername, ops.HostnameFromURL(acct.URL))
	if n > 0 {
		msg += fmt.Sprintf("\n%d clone(s) reconfigured", n)
	}
	return CredentialSetupResult{OK: true, Message: msg}
}

// signInGCM prepares GCM's helper entry without changing the account.
func signInGCM(acct config.Account, managed *config.GlobalConfig) (string, error) {
	host := ops.HostnameFromURL(acct.URL)
	resolve := credential.ResolveGCMToken
	var settings []string
	if managed != nil {
		settings = credential.GCMHelperArgs(acct, *managed)
		resolve = func(accountURL, username string) (string, string, error) {
			target := acct
			target.URL, target.Username = accountURL, username
			return credential.ResolveConfiguredGCMToken(context.Background(), target, *managed)
		}
	}

	// Check if GCM already has a stored credential.
	_, _, err := resolve(acct.URL, acct.Username)
	if err == nil {
		return acct.Username, nil
	}

	// Trigger interactive git credential fill — GCM opens its sign-in window
	// (password dialog or browser).
	scheme := "https"
	gitHost := host
	if managed != nil {
		if u, err := url.Parse(acct.URL); err == nil && u.Host != "" {
			scheme, gitHost = u.Scheme, u.Host
		}
	}
	input := fmt.Sprintf("protocol=%s\nhost=%s\nusername=%s\n\n", scheme, gitHost, acct.Username)

	// Run from home dir so repo-local .git/config credential overrides
	// don't interfere with GCM. Home has ~/.gitconfig with per-host settings.
	homeDir, _ := os.UserHomeDir()
	fillCtx, cancelFill := context.WithTimeout(context.Background(), gcmSignInTimeout)
	defer cancelFill()
	// The runner captures the output (a GUI launched without a console has
	// no valid stderr handle to forward to) and stops waiting two seconds
	// after a timeout: GCM may outlive the killed git and hold the pipes open.
	fill, err := git.Run(fillCtx, git.Request{Dir: homeDir, Args: append(slices.Clone(settings), "credential", "fill"),
		EnvExact: gcmSignInEnv(), Stdin: strings.NewReader(input)})
	out := fill.Stdout
	if err != nil {
		if fillCtx.Err() != nil {
			return "", errors.New(gcmSignInTimeoutMessage(acct.Username, host))
		}
		// What the helper printed is external text: scrub it like any error.
		detail := userText(string(fill.Stderr))
		if detail == "" {
			detail = userMsg(err)
		}
		return "", fmt.Errorf("GCM authentication failed for %s@%s: %s", acct.Username, host, detail)
	}

	// Parse the fill output — extract password and the actual username GCM used.
	gotPassword := false
	realUsername := acct.Username
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if pw, ok := strings.CutPrefix(line, "password="); ok && pw != "" {
			gotPassword = true
		}
		if u, ok := strings.CutPrefix(line, "username="); ok && u != "" {
			realUsername = u
		}
	}
	if !gotPassword {
		return "", fmt.Errorf("GCM returned no credential for %s@%s", acct.Username, host)
	}

	// Approve so git stores it persistently. Best-effort — modern GCM may
	// already persist during fill. We verify storage below.
	approveCtx, cancelApprove := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelApprove()
	_, _ = git.Run(approveCtx, git.Request{Dir: homeDir, Args: append(slices.Clone(settings), "credential", "approve"),
		EnvExact: gcmSignInEnv(), Stdin: bytes.NewReader(out)})

	// Verify the credential was actually stored.
	if _, _, err := resolve(acct.URL, realUsername); err != nil {
		return "", fmt.Errorf("GCM authentication completed but credential was not stored for %s@%s. Try running: git credential approve manually", realUsername, host)
	}

	return realUsername, nil
}

// CredentialStoreToken stores a PAT in the credential file for an account.
func (a *sessionAPI) CredentialStoreToken(accountKey, token string) CredentialSetupResult {
	return a.be().CredentialStoreToken(accountKey, token)
}

// credentialStoreTokenLocal is the local backend's CredentialStoreToken.
func (s *localSession) credentialStoreTokenLocal(accountKey, token string) CredentialSetupResult {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(accountKey)
	defer s.invalidateCredential(accountKey)
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()

	if !ok {
		return CredentialSetupResult{OK: false, Message: "Account not found"}
	}
	if acct.CredentialTransition != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(ops.ErrCredentialTransitionPending)}
	}

	if strings.TrimSpace(token) == "" {
		return CredentialSetupResult{OK: false, Message: "Token cannot be empty"}
	}

	if err := credential.StoreTokenWithAccount(accountKey, strings.TrimSpace(token), acct); err != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(err)}
	}

	// Reconfigure existing clones to use the current credential type.
	n := s.reconfigureClones(accountKey)
	msg := "Token stored in credential file"
	if n > 0 {
		msg += fmt.Sprintf("\n%d clone(s) reconfigured", n)
	}
	return CredentialSetupResult{OK: true, Message: msg, Findings: s.refreshCredentialAudit()}
}

// TokenGuideInfo holds where to create an account's PAT and the scopes it needs.
type TokenGuideInfo struct {
	CreationURL string `json:"creationURL"`
	Scopes      string `json:"scopes"`
}

// GetTokenGuide returns provider-specific PAT creation info.
func (a *sessionAPI) GetTokenGuide(accountKey string) TokenGuideInfo {
	return a.be().GetTokenGuide(accountKey)
}

// getTokenGuideLocal is the local backend's GetTokenGuide.
func (s *localSession) getTokenGuideLocal(accountKey string) TokenGuideInfo {
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()

	if !ok {
		return TokenGuideInfo{}
	}
	return TokenGuideInfo{
		CreationURL: provider.TokenCreationURL(acct.Provider, acct.URL),
		Scopes:      provider.TokenRequiredScopes(acct.Provider),
	}
}

// CredentialSetupSSH generates an SSH key and configures ~/.ssh/config.
func (a *sessionAPI) CredentialSetupSSH(accountKey string) CredentialSetupResult {
	return a.be().CredentialSetupSSH(accountKey)
}

// credentialSetupSSHLocal is the local backend's CredentialSetupSSH.
func (s *localSession) credentialSetupSSHLocal(accountKey string) CredentialSetupResult {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	return s.setupSSH(accountKey)
}

func (s *localSession) setupSSH(accountKey string) CredentialSetupResult {
	return s.runSSHSetup(accountKey, ops.SetupSSHCredential)
}

// runSSHSetup runs setup (pkg/ops, #244) on a snapshot of the config, then
// points the account's SSH block at the result, saves, and reconfigures the
// account's clones. On a remote host all of it happens on the host: the key
// stays there and only its public half comes back.
func (s *localSession) runSSHSetup(accountKey string, setup func(context.Context, *config.Config, string) (ops.SSHSetup, error)) CredentialSetupResult {
	s.invalidateCredential(accountKey)
	defer s.invalidateCredential(accountKey)
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	cfg := s.snapshotLocked()
	s.mu.Unlock()

	if !ok {
		return CredentialSetupResult{OK: false, Message: "Account not found"}
	}
	if acct.CredentialTransition != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(ops.ErrCredentialTransitionPending)}
	}

	result, err := setup(context.Background(), cfg, accountKey)
	if err != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(err)}
	}

	// The account is read again under the lock, so a change made meanwhile
	// is kept.
	s.mu.Lock()
	if cur, ok := s.cfg.Accounts[accountKey]; ok && ops.ApplySSHSetup(&cur, result) {
		_ = s.cfg.UpdateAccount(accountKey, cur)
		_ = s.saveConfig()
	}
	s.mu.Unlock()

	n := s.reconfigureClones(accountKey)

	keyName := fmt.Sprintf("gitbox-%s-sshkey", accountKey)
	msg := fmt.Sprintf("SSH Host %s and %s available.", result.Host, keyName)
	if n > 0 {
		msg += fmt.Sprintf("\n%d clone(s) reconfigured.", n)
	}

	// Check whether a PAT exists for API discovery.
	_, _, apiErr := credential.ResolveToken(acct, accountKey)

	return CredentialSetupResult{
		OK:           true,
		Message:      msg,
		NeedsPAT:     apiErr != nil,
		SSHPublicKey: result.PublicKey,
		SSHAddURL:    result.AddURL,
		SSHVerified:  result.Verified,
	}
}

// CredentialRegenerateSSH deletes the existing SSH key and config entry,
// then runs CredentialSetupSSH to create fresh ones.
func (a *sessionAPI) CredentialRegenerateSSH(accountKey string) CredentialSetupResult {
	return a.be().CredentialRegenerateSSH(accountKey)
}

// credentialRegenerateSSHLocal is the local backend's CredentialRegenerateSSH.
func (s *localSession) credentialRegenerateSSHLocal(accountKey string) CredentialSetupResult {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	return s.runSSHSetup(accountKey, ops.RegenerateSSHCredential)
}

// SSHAgentReportDTO compares an SSH account's key with the keys of the ssh
// agent the machine that runs git sees (#244): on a remote host, the
// client's agent when the connection forwards it. Fingerprints only, never
// key material.
type SSHAgentReportDTO struct {
	KeyFile            string   `json:"keyFile"`
	KeyFileFingerprint string   `json:"keyFileFingerprint"`
	AgentFingerprints  []string `json:"agentFingerprints"`
	AgentForwarded     bool     `json:"agentForwarded"`
	Match              bool     `json:"match"`
	IdentitiesOnly     bool     `json:"identitiesOnly"`
}

// CredentialSSHAgentReport reports which key git uses for an SSH account:
// its own key file or one of the agent's.
func (a *sessionAPI) CredentialSSHAgentReport(accountKey string) SSHAgentReportDTO {
	return a.be().CredentialSSHAgentReport(accountKey)
}

// credentialSSHAgentReportLocal is the local backend's
// CredentialSSHAgentReport. A missing account reports nothing.
func (s *localSession) credentialSSHAgentReportLocal(accountKey string) SSHAgentReportDTO {
	s.mu.Lock()
	_, ok := s.cfg.Accounts[accountKey]
	cfg := s.snapshotLocked()
	s.mu.Unlock()
	if !ok {
		return SSHAgentReportDTO{AgentFingerprints: []string{}}
	}
	r := credential.SSHAgentReport(context.Background(), cfg, accountKey)
	if r.AgentFingerprints == nil {
		r.AgentFingerprints = []string{}
	}
	return SSHAgentReportDTO{
		KeyFile:            r.KeyFile,
		KeyFileFingerprint: r.KeyFileFingerprint,
		AgentFingerprints:  r.AgentFingerprints,
		AgentForwarded:     r.AgentForwarded,
		Match:              r.Match,
		IdentitiesOnly:     r.IdentitiesOnly,
	}
}

// ─── Delete ───────────────────────────────────────────────────

// StopTrackingRepo forgets a repo and leaves its folder intact.
func (a *sessionAPI) StopTrackingRepo(sourceKey, repoKey string) error {
	return a.be().StopTrackingRepo(sourceKey, repoKey)
}

// DeleteRepoFolder deletes the clone folder when the Advanced window confirms.
func (a *sessionAPI) DeleteRepoFolder(sourceKey, repoKey string) error {
	if a.shell.GetUIMode() == uiModeSimple {
		return errDeleteFoldersAdvanced
	}
	return a.be().DeleteRepoFolder(sourceKey, repoKey)
}

var errDeleteFoldersAdvanced = errors.New("deleting clone folders requires Advanced mode")

func (s *localSession) stopTrackingRepoLocal(sourceKey, repoKey string) error {
	return s.changeRepoTracking(sourceKey, repoKey, ops.StopTrackingRepo)
}

func (s *localSession) deleteRepoFolderLocal(sourceKey, repoKey string) error {
	return s.changeRepoTracking(sourceKey, repoKey, func(cfg *config.Config, source, repo string) error {
		if r, ok := cfg.Sources[source].Repos[repo]; ok {
			if err := s.refuseBusyDeletion(status.RepoPath(cfg, source, repo, r)); err != nil {
				return err
			}
		}
		return ops.DeleteRepoClone(cfg, source, repo)
	})
}

func (s *localSession) changeRepoTracking(sourceKey, repoKey string, change func(*config.Config, string, string) error) error {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saveDeletion(func(cfg *config.Config) error { return change(cfg, sourceKey, repoKey) })
}

// saveDeletion checks the disk revision before any filesystem changes
// and keeps the config lock until the resulting config has been saved.
// The caller holds s.mu and s.maintenanceMu.
func (s *localSession) saveDeletion(change func(*config.Config) error) error {
	if err := s.saveRefused(); err != nil {
		return err
	}
	next, err := s.cfg.Clone()
	if err != nil {
		return err
	}
	base, err := s.cfgBase.Save(next, s.cfgPath, func(onDisk *config.Config) error {
		if onDisk != nil {
			config.PreserveClientPrefs(next, onDisk)
		}
		return change(next)
	})
	if err != nil {
		if isConfigChanged(err) {
			s.reloadAfterConflict()
		}
		return err
	}
	*s.cfg = *next
	s.setRevision(base)
	return nil
}

// AccountDeletionImpactDTO describes what a DeleteAccount call would remove.
// Lists are sorted for stable rendering.
type AccountDeletionImpactDTO struct {
	Account    string   `json:"account"`
	Sources    []string `json:"sources"`
	Mirrors    []string `json:"mirrors"`
	RepoCount  int      `json:"repo_count"`
	CloneCount int      `json:"clone_count"`
}

// AccountDeletionImpact reports the cascade effect of deleting the given
// account — every source and mirror that references it,
// plus the total repo count and how many are currently cloned on disk.
// Read-only.
func (a *sessionAPI) AccountDeletionImpact(accountKey string) AccountDeletionImpactDTO {
	return a.be().AccountDeletionImpact(accountKey)
}

// accountDeletionImpactLocal is the local backend's AccountDeletionImpact.
func (s *localSession) accountDeletionImpactLocal(accountKey string) AccountDeletionImpactDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.cfg.AccountDeletionImpact(accountKey)
	dto := AccountDeletionImpactDTO{
		Account:    accountKey,
		Sources:    r.Sources,
		Mirrors:    r.Mirrors,
		RepoCount:  r.RepoCount,
		CloneCount: ops.CountClonedRepos(s.cfg, accountKey),
	}
	if dto.Sources == nil {
		dto.Sources = []string{}
	}
	if dto.Mirrors == nil {
		dto.Mirrors = []string{}
	}
	return dto
}

// DeleteAccount removes the account and credentials. The Advanced window
// may explicitly opt in to removing tracked clone folders as well.
func (a *sessionAPI) DeleteAccount(accountKey string, removeFolders bool) ([]string, error) {
	if removeFolders && a.shell.GetUIMode() == uiModeSimple {
		return nil, errDeleteFoldersAdvanced
	}
	return a.be().DeleteAccount(accountKey, removeFolders)
}

func (s *localSession) deleteAccountLocal(accountKey string, removeFolders bool) ([]string, error) {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(accountKey)
	defer s.invalidateCredential(accountKey)
	s.mu.Lock()
	defer s.mu.Unlock()

	var failures []string
	err := s.saveDeletion(func(cfg *config.Config) error {
		if removeFolders {
			for _, source := range cfg.AccountDeletionImpact(accountKey).Sources {
				for repo, r := range cfg.Sources[source].Repos {
					if err := s.refuseBusyDeletion(status.RepoPath(cfg, source, repo, r)); err != nil {
						return err
					}
				}
			}
		}
		_, errs := ops.DeleteAccount(cfg, accountKey, removeFolders)
		for _, err := range errs {
			if _, ok := errors.AsType[*ops.CloneFolderError](err); !ok {
				return err
			}
			failures = append(failures, userMsg(err))
		}
		return errors.Join(errs...)
	})
	if len(failures) != 0 {
		return failures, nil
	}
	if err != nil {
		return nil, err
	}
	s.forgetPRAccountLocked(accountKey)
	return []string{}, nil
}

// ChangeCredentialType verifies a replacement before switching the account.
func (a *sessionAPI) ChangeCredentialType(accountKey, newType, token string) (ops.StepReport, error) {
	return a.be().ChangeCredentialType(accountKey, newType, token)
}

// CredentialDelete removes the credential artifacts for an account and clears
// its credential configuration so it can be set up from scratch.
func (a *sessionAPI) CredentialDelete(accountKey string) CredentialSetupResult {
	return a.be().CredentialDelete(accountKey)
}

// credentialDeleteLocal is the local backend's CredentialDelete.
func (s *localSession) credentialDeleteLocal(accountKey string) CredentialSetupResult {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(accountKey)
	defer s.invalidateCredential(accountKey)
	s.mu.Lock()
	defer s.mu.Unlock()

	msgs, err := ops.DeleteCredential(s.cfg, accountKey)
	if err != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(err)}
	}
	if err := s.saveConfig(); err != nil {
		return CredentialSetupResult{OK: false, Message: userMsg(err)}
	}
	return CredentialSetupResult{OK: true, Message: strings.Join(msgs, "\n")}
}

// ─── Discovery ────────────────────────────────────────────────

// DiscoverResult is a repo found during discovery.
type DiscoverResult struct {
	FullName    string `json:"fullName"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	Fork        bool   `json:"fork"`
	Archived    bool   `json:"archived"`
}

// Discover lists remote repos for an account. Emits discover:done event.
func (a *sessionAPI) Discover(accountKey string) { a.be().Discover(accountKey) }

// discoverLocal is the local backend's Discover. The listing is work of the
// refresh run: closing the session cancels it (#373).
func (s *localSession) discoverLocal(accountKey string) {
	s.goTracked(func() {
		ctx := s.refreshContext()
		s.mu.Lock()
		acct, ok := s.cfg.Accounts[accountKey]
		op := s.shell.newOperation().atRevision(s.configRevision)
		s.mu.Unlock()

		if !ok {
			emit(op, "discover:done", discoverDoneDTO{AccountKey: accountKey, Error: fmt.Sprintf("account %q not found", accountKey)})
			return
		}

		var repos []provider.RemoteRepo
		err := errServerUnreachable
		if s.reachable(ctx, serverAddr(acct)) {
			repos, err = ops.ListRemoteRepos(ctx, acct, accountKey)
		}
		if err != nil {
			emit(op, "discover:done", discoverDoneDTO{AccountKey: accountKey, Error: userMsg(err), Problem: problem(err)})
			return
		}

		results := make([]DiscoverResult, len(repos))
		for i, r := range repos {
			results[i] = DiscoverResult{
				FullName:    r.FullName,
				Description: r.Description,
				Private:     r.Private,
				Fork:        r.Fork,
				Archived:    r.Archived,
			}
		}

		emit(op, "discover:done", discoverDoneDTO{AccountKey: accountKey, Repos: results})
	})
}

// AddDiscoveredRepos adds discovered repos to the config and saves.
// The key can be either a source key or an account key — if it's an account
// key, the first source referencing that account is used.
func (a *sessionAPI) AddDiscoveredRepos(key string, repoNames []string) error {
	return a.be().AddDiscoveredRepos(key, repoNames)
}

// addDiscoveredReposLocal is the local backend's AddDiscoveredRepos.
func (s *localSession) addDiscoveredReposLocal(key string, repoNames []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ops.AddDiscoveredRepos(s.cfg, key, repoNames); err != nil {
		return err
	}
	return s.saveConfig()
}

// ─── Credential Verification ──────────────────────────────────

// CredentialStatus is the result of verifying an account's credentials.
type CredentialStatus struct {
	revision   uint64
	Problem    *ProblemDTO `json:"problem,omitempty"`
	Status     string      `json:"status"` // overall: "ok", "warning", "error", "none"
	Message    string      `json:"message"`
	Primary    string      `json:"primary"` // primary credential status
	PrimaryMsg string      `json:"primaryMsg"`
	PAT        string      `json:"pat"` // companion PAT status (for SSH/GCM)
	PATMsg     string      `json:"patMsg"`
	ExpiresAt  string      `json:"expiresAt,omitempty"` // RFC 3339; absent when unknown or never
}

// ─── Helpers ──────────────────────────────────────────────────

// ─── Mirror methods ──────────────────────────────────────────

// GetMirrorStatus checks live sync status for all repos in a mirror group.
// Runs async; emits "mirror:status" event with []MirrorStatusResult.
func (a *sessionAPI) GetMirrorStatus(mirrorKey string) { a.be().GetMirrorStatus(mirrorKey) }

// getMirrorStatusLocal is the local backend's GetMirrorStatus.
func (s *localSession) getMirrorStatusLocal(mirrorKey string) {
	s.goTracked(func() {
		s.mu.Lock()
		cfg := s.snapshotLocked()
		s.mu.Unlock()
		_ = s.checkMirrorStatus(s.refreshContext(), cfg, mirrorKey)
	})
}

func (s *localSession) checkMirrorStatus(ctx context.Context, cfg *config.Config, mirrorKey string) error {
	m, ok := cfg.Mirrors[mirrorKey]
	if !ok {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	// A mirror needs both of its servers: without one, every repo reads
	// unreachable at once instead of timing out one by one.
	online := s.reachable(ctx, serverAddr(cfg.Accounts[m.AccountSrc])) && s.reachable(ctx, serverAddr(cfg.Accounts[m.AccountDst]))
	var results []MirrorStatusResult
	var err error
	for repoKey := range m.Repos {
		if !online {
			err = errTaskPartial
			results = append(results, MirrorStatusResult{MirrorKey: mirrorKey, RepoKey: repoKey, Error: userMsg(errServerUnreachable)})
			continue
		}
		r := mirror.CheckStatus(ctx, cfg, mirrorKey, repoKey)
		if r.Error != "" {
			err = errTaskPartial
		}
		results = append(results, MirrorStatusResult{
			MirrorKey:  mirrorKey,
			RepoKey:    r.RepoKey,
			Direction:  r.Direction,
			OriginAcct: r.OriginAcct,
			BackupAcct: r.BackupAcct,
			SyncStatus: r.SyncStatus,
			HeadCommit: r.HeadCommit,
			OriginHead: r.OriginHead,
			BackupHead: r.BackupHead,
			Warning:    r.Warning,
			NeedsSetup: r.NeedsSetup,
			Error:      userText(r.Error),
		})
	}
	emit(s.shell.newOperation(), "mirror:status", results)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// SetupMirrorRepo runs API setup for a single mirror repo.
// Runs async; emits "mirror:setup:done" event with MirrorSetupResult.
// On success, stamps MirrorRepo.LastSync so CheckStatus can tell "never set up"
// from "set up and target is genuinely missing" (issue #59).
func (a *sessionAPI) SetupMirrorRepo(mirrorKey, repoKey string) {
	a.be().SetupMirrorRepo(mirrorKey, repoKey)
}

// setupMirrorRepoLocal is the local backend's SetupMirrorRepo: the setup
// runs in the background until the app closes.
func (s *localSession) setupMirrorRepoLocal(mirrorKey, repoKey string) {
	s.goTracked(func() { s.setupMirrorRepoRun(s.refreshContext(), mirrorKey, repoKey) })
}

// setupMirrorRepoRun sets up one mirror repo and emits mirror:setup:done.
// It stops when ctx is cancelled, and after mirrorSetupTimeout.
func (s *localSession) setupMirrorRepoRun(ctx context.Context, mirrorKey, repoKey string) {
	s.mu.Lock()
	cfg := s.snapshotLocked()
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, mirrorSetupTimeout)
	defer cancel()

	r := mirror.SetupMirror(ctx, cfg, mirrorKey, repoKey)
	result := MirrorSetupResult{
		MirrorKey:    mirrorKey,
		RepoKey:      r.RepoKey,
		Created:      r.Created,
		Mirrored:     r.Mirrored,
		Method:       r.Method,
		Instructions: r.Instructions,
		Error:        userText(r.Error),
	}

	if r.Error == "" {
		s.mu.Lock()
		if m, ok := s.cfg.Mirrors[mirrorKey]; ok {
			if mr, ok := m.Repos[repoKey]; ok {
				mr.LastSync = time.Now().UTC().Format(time.RFC3339)
				m.Repos[repoKey] = mr
				s.cfg.Mirrors[mirrorKey] = m
				_ = s.saveConfig()
			}
		}
		s.mu.Unlock()
	}

	emit(s.shell.newOperation(), "mirror:setup:done", result)
}

// AddMirrorGroup creates a new mirror group pairing two accounts.
func (a *sessionAPI) AddMirrorGroup(key, accountSrc, accountDst string) error {
	return a.be().AddMirrorGroup(key, accountSrc, accountDst)
}

// addMirrorGroupLocal is the local backend's AddMirrorGroup.
func (s *localSession) addMirrorGroupLocal(key, accountSrc, accountDst string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	m := config.Mirror{
		AccountSrc: accountSrc,
		AccountDst: accountDst,
	}
	if err := s.cfg.AddMirror(key, m); err != nil {
		return err
	}
	return s.saveConfig()
}

// DeleteMirrorGroup removes a mirror group and all its repos.
func (a *sessionAPI) DeleteMirrorGroup(key string) error { return a.be().DeleteMirrorGroup(key) }

// deleteMirrorGroupLocal is the local backend's DeleteMirrorGroup.
func (s *localSession) deleteMirrorGroupLocal(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.cfg.DeleteMirror(key); err != nil {
		return err
	}
	return s.saveConfig()
}

// AddMirrorRepo adds a repo to a mirror group.
func (a *sessionAPI) AddMirrorRepo(mirrorKey, repoKey, direction, origin string) error {
	return a.be().AddMirrorRepo(mirrorKey, repoKey, direction, origin)
}

// addMirrorRepoLocal is the local backend's AddMirrorRepo.
func (s *localSession) addMirrorRepoLocal(mirrorKey, repoKey, direction, origin string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	repo := config.MirrorRepo{
		Direction: direction,
		Origin:    origin,
	}
	if err := s.cfg.AddMirrorRepo(mirrorKey, repoKey, repo); err != nil {
		return err
	}
	return s.saveConfig()
}

// DeleteMirrorRepo removes a repo from a mirror group.
func (a *sessionAPI) DeleteMirrorRepo(mirrorKey, repoKey string) error {
	return a.be().DeleteMirrorRepo(mirrorKey, repoKey)
}

// deleteMirrorRepoLocal is the local backend's DeleteMirrorRepo.
func (s *localSession) deleteMirrorRepoLocal(mirrorKey, repoKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.cfg.DeleteMirrorRepo(mirrorKey, repoKey); err != nil {
		return err
	}
	return s.saveConfig()
}

// ListRemoteRepos returns the repo list for an account, for use in mirror repo pickers.
func (a *sessionAPI) ListRemoteRepos(accountKey string) []DiscoverResult {
	return a.be().ListRemoteRepos(accountKey)
}

// listRemoteReposLocal is the local backend's ListRemoteRepos.
func (s *localSession) listRemoteReposLocal(accountKey string) []DiscoverResult {
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()
	if !ok {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	repos, err := ops.ListRemoteRepos(ctx, acct, accountKey)
	if err != nil {
		return nil
	}

	results := make([]DiscoverResult, len(repos))
	for i, r := range repos {
		results[i] = DiscoverResult{
			FullName:    r.FullName,
			Description: r.Description,
			Private:     r.Private,
			Fork:        r.Fork,
			Archived:    r.Archived,
		}
	}
	return results
}

// ListAccountOrgs returns the organizations/namespaces available for an account.
// The first entry is always the personal username.
func (a *sessionAPI) ListAccountOrgs(accountKey string) ([]string, error) {
	return a.be().ListAccountOrgs(accountKey)
}

// listAccountOrgsLocal is the local backend's ListAccountOrgs.
func (s *localSession) listAccountOrgsLocal(accountKey string) ([]string, error) {
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("account %q not found", accountKey)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return ops.ListAccountOrgs(ctx, acct, accountKey)
}

// CreateNewRepo creates a repository on the provider and optionally adds it
// to the config and clones it locally.
func (a *sessionAPI) CreateNewRepo(accountKey, owner, repoName, description string, private, cloneAfter bool, root string) error {
	return a.be().CreateNewRepo(accountKey, owner, repoName, description, private, cloneAfter, root)
}

// createNewRepoLocal is the local backend's CreateNewRepo.
func (s *localSession) createNewRepoLocal(accountKey, owner, repoName, description string, private, cloneAfter bool, root string) error {
	// Checked before the repository is created on the provider (#241).
	if root != "" {
		if _, err := hostPath(root); err != nil {
			return err
		}
	}
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("account %q not found", accountKey)
	}

	ctx, cancel := context.WithTimeout(context.Background(), createRepoTimeout)
	defer cancel()

	if err := ops.CreateRemoteRepo(ctx, acct, accountKey, owner, repoName, description, private); err != nil {
		return err
	}

	if cloneAfter {
		// Build the full repo key: owner/name.
		repoKey := owner + "/" + repoName

		// Add to config as a source and save.
		s.mu.Lock()
		sourceKey := accountKey
		src, srcOK := s.cfg.Sources[sourceKey]
		if !srcOK {
			src = config.Source{
				Account: accountKey,
				Repos:   make(map[string]config.Repo),
			}
		}
		src.Repos[repoKey] = config.Repo{}
		s.cfg.Sources[sourceKey] = src
		saveErr := s.saveConfig()
		s.mu.Unlock()
		if saveErr != nil {
			return fmt.Errorf("saving config: %w", saveErr)
		}

		// Trigger clone (reuses existing async clone flow).
		s.cloneRepoLocal(sourceKey, repoKey, root)
	}

	return nil
}

// DiscoverMirrors scans all account pairs to detect mirror relationships.
// Runs async; emits "mirror:discover:done" event with results.
func (a *sessionAPI) DiscoverMirrors() { a.be().DiscoverMirrors() }

// discoverMirrorsLocal is the local backend's DiscoverMirrors. Like
// discoverLocal, it runs as work of the refresh run.
func (s *localSession) discoverMirrorsLocal() {
	s.goTracked(func() {
		s.mu.Lock()
		cfg := s.snapshotLocked()
		op := s.shell.newOperation().atRevision(s.configRevision)
		s.mu.Unlock()

		ctx, cancel := context.WithTimeout(s.refreshContext(), 120*time.Second)
		defer cancel()

		if !s.anyServerReachable(ctx, cfg) {
			emit(op, "mirror:discover:done", mirrorDiscoverDoneDTO{Error: userMsg(errServerUnreachable)})
			return
		}
		results, err := mirror.DiscoverMirrors(ctx, cfg, func(p mirror.DiscoverProgress) {
			emit(op, "mirror:discover:progress", mirrorDiscoverProgressDTO(p))
		})
		if err != nil {
			emit(op, "mirror:discover:done", mirrorDiscoverDoneDTO{Error: userMsg(err)})
			return
		}
		emit(op, "mirror:discover:done", mirrorDiscoverDoneDTO{Results: results})
	})
}

// ApplyDiscoveredMirrors merges discovered mirrors into the config.
func (a *sessionAPI) ApplyDiscoveredMirrors() error { return a.be().ApplyDiscoveredMirrors() }

// applyDiscoveredMirrorsLocal is the local backend's ApplyDiscoveredMirrors.
func (s *localSession) applyDiscoveredMirrorsLocal() error {
	// The discovery talks to every server for up to two minutes: it runs on
	// a snapshot without the lock (#173). ApplyDiscovery only adds, so it is
	// safe against a config that changed meanwhile.
	s.mu.Lock()
	snap := s.snapshotLocked()
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), discoverMirrorsTimeout)
	defer cancel()

	discover := s.discoverMirrors
	if discover == nil {
		discover = mirror.DiscoverMirrors
	}
	results, err := discover(ctx, snap, nil)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	added, _ := mirror.ApplyDiscovery(s.cfg, results)
	if added > 0 {
		return s.saveConfig()
	}
	return nil
}

// CheckMirrorCredentials checks whether an account has the portable PAT
// needed for mirror operations (remote servers can't use GCM OAuth tokens).
func (a *sessionAPI) CheckMirrorCredentials(accountKey string) MirrorCredentialCheck {
	return a.be().CheckMirrorCredentials(accountKey)
}

// checkMirrorCredentialsLocal is the local backend's CheckMirrorCredentials.
func (s *localSession) checkMirrorCredentialsLocal(accountKey string) MirrorCredentialCheck {
	s.mu.Lock()
	acct, ok := s.cfg.GetAccountByKey(accountKey)
	s.mu.Unlock()

	if !ok {
		return MirrorCredentialCheck{AccountKey: accountKey, Message: "account not found"}
	}

	_, _, err := credential.ResolveMirrorToken(acct, accountKey)
	if err != nil {
		needsPAT := acct.DefaultCredentialType == "gcm"
		msg := "No portable PAT found."
		if needsPAT {
			msg = "GCM accounts need a separate PAT for mirrors. Store one with the token setup."
		}
		return MirrorCredentialCheck{
			AccountKey:     accountKey,
			HasMirrorToken: false,
			NeedsPAT:       needsPAT,
			Message:        msg,
		}
	}
	return MirrorCredentialCheck{
		AccountKey:     accountKey,
		HasMirrorToken: true,
		Message:        "Mirror token available.",
	}
}

// ── Doctor: external-tool detection ────────────────────────────────────────

// DoctorToolDTO mirrors one doctor.Result in a JSON-friendly shape for the
// Svelte frontend. Includes a "required" flag derived from the current
// config so the UI can highlight missing required tools.
type DoctorToolDTO struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Purpose     string `json:"purpose"`
	Found       bool   `json:"found"`
	Path        string `json:"path,omitempty"`
	Version     string `json:"version,omitempty"`
	Required    bool   `json:"required"`
	RequiredFor string `json:"requiredFor,omitempty"`
	InstallHint string `json:"installHint,omitempty"`
}

// DoctorReport is the full "System check" result: the tool list plus a
// rolled-up status for required tools and credential permissions.
type DoctorReport struct {
	CredentialFindings []credential.Finding `json:"credentialFindings"`
	Tools              []DoctorToolDTO      `json:"tools"`
	AllOK              bool                 `json:"allOk"`      // true when required tools and credential permissions pass
	MissingReq         int                  `json:"missingReq"` // count of required tools that are missing
	MissingOpt         int                  `json:"missingOpt"` // count of optional tools that are missing
}

// DoctorPrecheckDTO is the point-of-use answer for "is credential type X
// installable on this host?".
type DoctorPrecheckDTO struct {
	OK      bool            `json:"ok"`
	Summary string          `json:"summary,omitempty"`
	Hint    string          `json:"hint,omitempty"`
	Missing []DoctorToolDTO `json:"missing,omitempty"`
}

// DoctorRun probes every tool gitbox knows about and annotates each with
// whether it's required for the current config. Used by the GUI Settings
// "System check" row.
func (a *sessionAPI) DoctorRun() DoctorReport { return a.be().DoctorRun() }

// doctorRunLocal is the local backend's DoctorRun.
func (s *localSession) doctorRunLocal() DoctorReport {
	s.mu.Lock()
	cfg := s.snapshotLocked()
	s.mu.Unlock()

	results := doctor.Check(doctor.StandardTools())
	required := gatherRequiredTools(cfg)

	findings := s.refreshCredentialAudit()
	return makeDoctorReport(results, required, findings)
}

func makeDoctorReport(results []doctor.Result, required map[string]string, findings []credential.Finding) DoctorReport {
	report := DoctorReport{Tools: make([]DoctorToolDTO, 0, len(results)), CredentialFindings: findings, AllOK: len(findings) == 0}
	for _, r := range results {
		reason, isRequired := required[r.Tool.Name]
		dto := DoctorToolDTO{
			Name:        r.Tool.Name,
			DisplayName: r.Tool.DisplayName,
			Purpose:     r.Tool.Purpose,
			Found:       r.Found,
			Path:        r.Path,
			Version:     r.Version,
			Required:    isRequired,
			RequiredFor: reason,
			InstallHint: r.InstallHint(),
		}
		report.Tools = append(report.Tools, dto)
		if !r.Found {
			if isRequired {
				report.AllOK = false
				report.MissingReq++
			} else {
				report.MissingOpt++
			}
		}
	}
	return report
}

// DoctorPrecheck runs a point-of-use check for a single credential type.
// Called by the GUI add-account / change-credential-type flows BEFORE the
// user commits, so they learn about a missing dependency with an install
// command instead of hitting a cryptic error at auth time.
func (a *sessionAPI) DoctorPrecheck(credentialType string) DoctorPrecheckDTO {
	return a.be().DoctorPrecheck(credentialType)
}

// doctorPrecheckLocal is the local backend's DoctorPrecheck.
func (s *localSession) doctorPrecheckLocal(credentialType string) DoctorPrecheckDTO {
	pc := doctor.PrecheckForCredentialType(credentialType)
	out := DoctorPrecheckDTO{OK: pc.OK, Summary: pc.Summary, Hint: pc.Hint}
	for _, m := range pc.Missing {
		out.Missing = append(out.Missing, DoctorToolDTO{
			Name:        m.Tool.Name,
			DisplayName: m.Tool.DisplayName,
			Purpose:     m.Tool.Purpose,
			Found:       false,
			InstallHint: m.InstallHint(),
		})
	}
	return out
}

// gatherRequiredTools reads the config and returns, for each tool name,
// the reason it is required (or not in the map at all if purely optional).
func gatherRequiredTools(cfg *config.Config) map[string]string {
	required := map[string]string{
		"git": "always — core dependency",
	}
	if cfg == nil {
		return required
	}
	var anyGCM, anySSH bool
	for _, acct := range cfg.Accounts {
		switch acct.DefaultCredentialType {
		case "gcm":
			anyGCM = true
		case "ssh":
			anySSH = true
		}
	}
	if anyGCM {
		required["git-credential-manager"] = "you have accounts using the gcm credential type"
	}
	if anySSH {
		required["ssh"] = "you have accounts using the ssh credential type"
		required["ssh-keygen"] = "you have accounts using the ssh credential type"
		required["ssh-add"] = "you have accounts using the ssh credential type"
	}
	return required
}
