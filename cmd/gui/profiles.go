package main

// Terminal Profiles bridge (issue #69 v2.1 schema, simplified by issue #71).
//
// Detection, OS-aware composition, and merge logic now live in
// pkg/terminals — this file only exposes the Wails bridge surface that
// the Svelte frontend talks to: DTOs, save/open methods, and the
// RedetectProfiles and MissingModernTerminal entry points.
// It is the only terminal launch path; the v2.0 global.terminals list is
// only read to migrate old configs (pkg/config.MigrateLegacyTerminals).

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/launch"
	"github.com/LuisPalacios/gitbox/pkg/terminals"
)

// ─── DTOs (mirrored in cmd/gui/frontend/src/lib/types.ts) ─────────────────

// TerminalAppInfo is the wire shape for a TerminalApp shipped to the Svelte
// frontend.
type TerminalAppInfo struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Command      string   `json:"command"`
	ArgsTemplate []string `json:"args_template"`
}

// ShellInfo is the wire shape for a Shell shipped to the Svelte frontend.
type ShellInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// TerminalProfileInfo is the wire shape for a TerminalProfile shipped to the
// Svelte frontend. The Source field is internal to the engine — it gates
// the delete-vs-hide UX rule (only Source="user" rows are deletable) and is
// never displayed in the Manager.
type TerminalProfileInfo struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	TerminalID string   `json:"terminal"`
	ShellID    string   `json:"shell"`
	Args       []string `json:"args"`
	Default    bool     `json:"default"`
	Preferred  bool     `json:"preferred"`
	Hidden     bool     `json:"hidden"`
	Source     string   `json:"source"` // internal — never display
}

// ─── Save bridges ─────────────────────────────────────────────────────────

// SaveTerminalProfilesDTO is the entry point for the terminal settings. It accepts
// the DTO shape the frontend already speaks
// (JSON-tagged structs, no nil slices) and converts to config types before
// persisting.
func (a *App) SaveTerminalProfilesDTO(apps []TerminalAppInfo, shells []ShellInfo, profiles []TerminalProfileInfo) error {
	cfgApps := make([]config.TerminalApp, 0, len(apps))
	for _, app := range apps {
		cfgApps = append(cfgApps, config.TerminalApp{
			ID:           app.ID,
			Name:         app.Name,
			Command:      app.Command,
			ArgsTemplate: append([]string(nil), app.ArgsTemplate...),
		})
	}
	cfgShells := make([]config.ShellEntry, 0, len(shells))
	for _, s := range shells {
		cfgShells = append(cfgShells, config.ShellEntry{
			ID:      s.ID,
			Name:    s.Name,
			Command: s.Command,
			Args:    append([]string(nil), s.Args...),
		})
	}
	cfgProfiles := make([]config.TerminalProfile, 0, len(profiles))
	for _, p := range profiles {
		cfgProfiles = append(cfgProfiles, config.TerminalProfile{
			ID:         p.ID,
			Name:       p.Name,
			TerminalID: p.TerminalID,
			ShellID:    p.ShellID,
			Args:       append([]string(nil), p.Args...),
			Default:    p.Default,
			Preferred:  p.Preferred,
			Hidden:     p.Hidden,
			Source:     p.Source,
		})
	}
	return a.saveTerminalProfiles(cfgApps, cfgShells, cfgProfiles)
}

// saveTerminalProfiles overwrites the persisted terminal-profile arrays with
// the caller-supplied set, normalises the Default flag (exactly one), and
// persists.
func (a *App) saveTerminalProfiles(apps []config.TerminalApp, shells []config.ShellEntry, profiles []config.TerminalProfile) error {
	terminals.EnforceSingleDefault(profiles)
	return a.clientPrefs().Update(func(p *config.ClientPrefs) {
		p.TerminalApps = append([]config.TerminalApp(nil), apps...)
		p.Shells = append([]config.ShellEntry(nil), shells...)
		p.TerminalProfiles = append([]config.TerminalProfile(nil), profiles...)
	})
}

// ─── Sync / re-detect / missing-modern bridges ────────────────────────────

// syncProfiles reconciles config's TerminalApps + Shells + TerminalProfiles
// arrays with what the host catalog reports as installed. Idempotent — only
// writes when the resulting payload differs from what's already persisted.
func (a *App) syncProfiles() { syncTerminalProfiles(a.clientPrefs()) }

// syncTerminalProfiles is syncProfiles on the preferences of store.
func syncTerminalProfiles(store prefsStore) {
	detected := terminals.Detect(runtime.GOOS)
	// ApplyDetection works on a Config and only touches the terminal keys,
	// so it runs on a scratch one that holds just the preferences.
	apply := func(p *config.ClientPrefs) bool {
		scratch := &config.Config{}
		config.ApplyPrefs(scratch, *p)
		if !terminals.ApplyDetection(scratch, detected, runtime.GOOS) {
			return false
		}
		*p = config.ExtractPrefs(scratch)
		return true
	}
	if p := store.Get(); !apply(&p) {
		return
	}
	_ = store.Update(func(p *config.ClientPrefs) { apply(p) })
}

// RedetectProfiles re-runs terminal profile detection and returns the refreshed config DTO.
// Detection is local, so it never asks the backend; the config it returns
// is the backend's with the refreshed preferences laid over it.
func (a *sessionAPI) RedetectProfiles() (ConfigDTO, error) {
	a.shell.syncProfiles()
	return a.GetConfig()
}

// redetectProfilesLocal is the local backend's RedetectProfiles.
func (s *localSession) redetectProfilesLocal() (ConfigDTO, error) {
	syncTerminalProfiles(sharedPrefs{s})
	return s.getConfigLocal()
}

// MissingModernTerminal reports whether the GUI banner ("install Windows
// Terminal for the best experience") should fire. True only on Windows when
// no shell-token-aware Terminal is installed.
func (a *App) MissingModernTerminal() bool {
	return a.localSession.missingModernTerminal()
}

// missingModernTerminal is MissingModernTerminal on this session's config.
func (s *localSession) missingModernTerminal() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return terminals.MissingModernTerminal(s.cfg, runtime.GOOS)
}

// ─── Profile launch (resolves a profile id and routes through the existing
// openTerminal* path so the Windows console-flash workaround stays in one
// place). ─────────────────────────────────────────────────────────────────

// OpenProfile launches the given profile in the given folder. In a session
// that launches over ssh the folder is the host's: the profile's terminal
// runs ssh -t into it (#243, remote_launch.go).
func (a *App) OpenProfile(path, profileID string) error {
	if a.capabilities().SSHLaunch {
		return a.api(a.activeSession()).openRemoteTerminal(path, profileID, nil, nil)
	}
	return a.localSession.launchProfile(path, profileID, nil, nil)
}

// OpenAccountProfile launches the given profile in the account's parent
// folder. In a session that launches over ssh the host resolves the folder.
func (a *sessionAPI) OpenAccountProfile(accountKey, profileID string) error {
	if a.capabilities().SSHLaunch {
		dir, err := a.remoteAccountFolder(accountKey)
		if err != nil {
			return err
		}
		return a.openRemoteTerminal(dir, profileID, nil, nil)
	}
	return a.be().OpenAccountProfile(accountKey, profileID)
}

// openAccountProfileLocal is the local backend's OpenAccountProfile.
func (s *localSession) openAccountProfileLocal(accountKey, profileID string) error {
	path, err := s.resolveAccountFolder(accountKey)
	if err != nil {
		return err
	}
	return s.launchProfile(path, profileID, nil, nil)
}

// launchProfile resolves a profile (plain, or hosting an AI harness when
// harnessArgv is non-empty) through the shared pkg/terminals resolver and
// executes it. harnessEnv are the variables the harness gets inside its
// shell: the account's harness profile (#520). The resolver owns the argv
// rules; this method only owns the exec side.
func (s *localSession) launchProfile(path, profileID string, harnessArgv []string, harnessEnv []launch.EnvVar) error {
	if profileID == "" {
		return fmt.Errorf("profile id is required")
	}
	global := s.globalConfig()
	l, err := terminals.ResolveLaunch(terminals.LaunchRequest{
		Global:       global,
		ProfileID:    profileID,
		Path:         path,
		HarnessArgv:  harnessArgv,
		HarnessEnv:   harnessEnv,
		DefaultShell: os.Getenv("SHELL"),
	})
	if err != nil {
		return err
	}
	return localLaunch(path, l)
}

// localLaunch starts what a local launch resolved. Tests replace it to see
// the launch without starting anything, as remoteSpawn does for a remote
// one.
var localLaunch = runLaunch

// globalConfig is a shallow copy of the config's global section, read
// under s.mu.
func (s *localSession) globalConfig() config.GlobalConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Global
}

// runLaunch executes a resolved Launch. AppleScript launches go through
// osascript (macOS Terminal.app / iTerm harness path); everything else
// through openTerminalRawAt, which owns the Windows console-flash rules.
// First osascript run may prompt the user for Automation permission
// (macOS Privacy → Automation) — a one-time OS-level consent, not a gitbox
// prompt.
func runLaunch(path string, l terminals.Launch) error {
	if l.AppleScript != "" {
		cmd := exec.Command("osascript", "-e", l.AppleScript)
		cmd.Env = git.Environ()
		git.HideWindow(cmd)
		return cmd.Start()
	}
	return openTerminalRawAt(path, l.Command, l.Args, l.IsConsole, l.Env)
}

// ─── Window-mode + sub-process Manager window ─────────────────────────────

// GetWindowMode reports which UI the current process should render. Returns
// "terminals" for the dedicated Profile-editor sub-process spawned by
// OpenTerminalsManagerWindow, and "main" otherwise.
func (a *App) GetWindowMode() string {
	if a.windowMode == "" {
		return "main"
	}
	return a.windowMode
}

// OpenTerminalsManagerWindow spawns the current binary as a sub-process with
// --terminals-window so the Profile editor lives in its own OS window
// (issue #69).
func (a *App) OpenTerminalsManagerWindow() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate gitbox binary: %w", err)
	}
	args := []string{
		"--terminals-window",
		fmt.Sprintf("--parent-pid=%d", os.Getpid()),
	}
	if a.testMode {
		args = append(args, "--test-mode")
	}

	a.terminalsMu.Lock()
	defer a.terminalsMu.Unlock()

	havePrevious := a.terminalsCmd != nil

	cmd := exec.Command(exe, args...)
	// Do NOT call git.HideWindow here — see comment in original implementation:
	// the sub-process is /SUBSYSTEM:WINDOWS Wails GUI; HideWindow=SW_HIDE
	// would translate via STARTUPINFO and make the Manager window start
	// hidden, requiring a second click to reveal it.
	configureChildLifetime(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	linkChildLifetimeToParent(cmd.Process)

	if havePrevious {
		// Subprocess already alive — this spawn is just a dedupe-trigger.
		go func(c *exec.Cmd) { _, _ = c.Process.Wait() }(cmd)
		return nil
	}

	a.terminalsCmd = cmd
	go func(c *exec.Cmd) {
		_, _ = c.Process.Wait()
		a.terminalsMu.Lock()
		if a.terminalsCmd == c {
			a.terminalsCmd = nil
		}
		a.terminalsMu.Unlock()
	}(cmd)

	return nil
}

// ─── Plain-launch helper (no harness splice) ──────────────────────────────

// openTerminalRawAt launches a terminal command + args in a folder without
// any token expansion — args are passed straight through.
//
// Windows callers must pass `isConsole` correctly:
//
//   - true  — `command` is a console-subsystem .exe (pwsh, cmd, bash,
//     wsl, …). Wrap in `cmd.exe /C start "" /D <path>` so it gets a
//     fresh console; without the wrapper, console apps inherit the
//     /SUBSYSTEM:WINDOWS parent's null stdio and exit immediately.
//   - false — `command` is a GUI-subsystem terminal app (wezterm-gui.exe,
//     mintty.exe, alacritty.exe, …). Launch directly. The cmd.exe
//     wrapper is harmful here: it flashes a brief cmd.exe console
//     window before the terminal appears (issue #71 follow-up — the
//     "quick window that flashes and disappears").
//
// `extraEnv` is the user-config-derived env splice from the EXECUTION
// pillar lookup (#72). When non-nil, each KEY=VAL is appended on top of
// the base env so it overrides any pre-existing definition. nil means
// "no override".
func openTerminalRawAt(path, command string, args []string, isConsole bool, extraEnv map[string]string) error {
	if command == "" {
		return fmt.Errorf("command is required")
	}
	var cmd *exec.Cmd
	if isWindows() {
		if isConsole {
			startArgs := make([]string, 0, 6+len(args))
			startArgs = append(startArgs, "/C", "start", "", "/D", path, command)
			startArgs = append(startArgs, args...)
			cmd = exec.Command("cmd.exe", startArgs...)
			git.HideWindow(cmd)
			cmd.Env = sanitizeWindowsTerminalEnv(git.Environ())
		} else {
			cmd = exec.Command(command, args...)
			cmd.Dir = path
			cmd.Env = sanitizeWindowsTerminalEnv(git.Environ())
		}
	} else {
		cmd = exec.Command(command, args...)
		cmd.Dir = path
		cmd.Env = git.Environ()
	}
	cmd.Env = appendEnvOverlay(cmd.Env, extraEnv)
	return cmd.Start()
}

// appendEnvOverlay layers `overlay` on top of `base`, returning a new slice
// of "KEY=VAL" entries where overlay keys override any pre-existing
// definition. Returns base unchanged when overlay is empty.
func appendEnvOverlay(base []string, overlay map[string]string) []string {
	if len(overlay) == 0 {
		return base
	}
	idx := make(map[string]int, len(base))
	for i, kv := range base {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			continue
		}
		idx[kv[:eq]] = i
	}
	out := append([]string(nil), base...)
	for k, v := range overlay {
		entry := k + "=" + v
		if i, ok := idx[k]; ok {
			out[i] = entry
			continue
		}
		out = append(out, entry)
	}
	return out
}
