package main

import (
	"context"
	"errors"
)

// Session capabilities (#353, #376): what a session offers the window that
// shows it. A binding whose behaviour depends on where the session runs asks
// its session's capabilities, never the kind of window process, so a window
// that holds a local and a remote session answers each one by its own.

// sessionKind says where a session runs: on this machine or on a remote host.
type sessionKind int

const (
	sessionLocal sessionKind = iota
	sessionRemote
)

// SessionCapabilities is the set of features a session offers. A false
// value refuses the feature or takes its remote path; the comment of each
// field names the bindings that ask it.
type SessionCapabilities struct {
	// FileManager: this computer's file manager reveals the session's
	// folders (OpenInExplorer, OpenAccountFolder).
	FileManager bool `json:"fileManager"`
	// LocalEditor: this computer's default application opens the
	// session's files (OpenFileInEditor, OpenRepoConfigInEditor).
	LocalEditor bool `json:"localEditor"`
	// FolderPicker: the native folder picker picks a folder of the
	// session (PickFolder); without it the window takes a typed path
	// (ValidateRemotePath).
	FolderPicker bool `json:"folderPicker"`
	// GCM: Git Credential Manager is offered. A host refuses it itself
	// (gcmRemoteError); the window hides it (gcmRemote.ts).
	GCM bool `json:"gcm"`
	// Autostart: GitboxApp can start at login for the session; a remote
	// window keeps it off (readonly.ts).
	Autostart bool `json:"autostart"`
	// Recipes: recipe export and import read and change the session's
	// config (recipe.go).
	Recipes bool `json:"recipes"`
	// Diagnostics: the diagnostics preview and export (diagnostics.go).
	Diagnostics bool `json:"diagnostics"`
	// AllCalls: every binding runs. Without it only the calls the host
	// serves run, and the window refuses the rest (refuseUnserved,
	// readonly.ts).
	AllCalls bool `json:"allCalls"`
	// UpdateCheck: the window's shell runs the update check for the
	// session (ensureWindowTasks, RunTask).
	UpdateCheck bool `json:"updateCheck"`
	// SharedPrefs: the window's preferences are client keys of the
	// session's own config, so the session sets them itself.
	SharedPrefs bool `json:"sharedPrefs"`
	// SavesLayout: the session saves the folded account groups and
	// parent clones (SetCollapsed).
	SavesLayout bool `json:"savesLayout"`
	// SSHLaunch: editors, terminals and AI harnesses open the session's
	// folders over ssh from this computer (remote_launch.go).
	SSHLaunch bool `json:"sshLaunch"`
	// TerminalProfiles: the session edits this computer's terminal
	// profiles (SaveTerminalProfilesDTO, RedetectProfiles). They belong to
	// this computer, so only the local session's Terminals page edits
	// them (#598).
	TerminalProfiles bool `json:"terminalProfiles"`
	// AITools: the session edits the AI tool list of the config it shows
	// (SaveAIHarnessesDTO): names, commands, args, and the default and
	// hidden flags. Only a local session edits it; a window that shows a
	// remote host reads the host's flags and changes nothing (#608).
	AITools bool `json:"aiTools"`
}

var (
	localCapabilities = SessionCapabilities{
		FileManager: true, LocalEditor: true, FolderPicker: true, GCM: true,
		Autostart: true, Recipes: true, Diagnostics: true, AllCalls: true,
		UpdateCheck: true, SharedPrefs: true, SavesLayout: true, TerminalProfiles: true,
		AITools: true,
	}
	remoteCapabilities = SessionCapabilities{SSHLaunch: true}
)

// kind is where the session runs. A backend set in a test (App.backend)
// replaces the session's own; a RemoteBackend there talks to a host.
func (m *managedSession) kind() sessionKind {
	if m.remote != nil {
		return sessionRemote
	}
	if _, ok := m.backend.(*RemoteBackend); ok {
		return sessionRemote
	}
	return sessionLocal
}

// capabilities is what the session offers the window.
func (m *managedSession) capabilities() SessionCapabilities {
	if m.kind() == sessionRemote {
		return remoteCapabilities
	}
	return localCapabilities
}

// formatError turns the error of a call on the session into what the
// window receives. A remote session's call carries its code and catalog
// hint, so the window translates what the host's backend raised (#240);
// a local session's carries its plain message.
func (m *managedSession) formatError(err error) any {
	if m.kind() == sessionRemote {
		return windowError(err)
	}
	return localWindowError(err)
}

// startTasks starts the session's checks in the window: the local
// session's own, or the fleet checks the window drives on a remote host
// (unless the host's daemon runs them, managedSession.applyFreshness).
func (m *managedSession) startTasks(ctx context.Context) {
	if m.kind() == sessionRemote {
		m.scheduler().start(ctx, m.fleetTasks())
		return
	}
	m.local.startTasks(true)
}

// capabilities is what the session the window shows offers.
func (a *App) capabilities() SessionCapabilities { return a.activeSession().capabilities() }

// formatError is the window's Wails ErrorFormatter. The session of the call
// formats it, not the window process: an error of SessionCall carries its
// session (sessionError), and any other comes from a binding of the default
// session, which today's bindings address (#378).
func (a *App) formatError(err error) any {
	if se, ok := errors.AsType[*sessionError](err); ok {
		return se.session.formatError(se.err)
	}
	return a.sessions().defaultSession().formatError(err)
}

// refuseWithout stops an action the session does not offer: one that has
// no remote equivalent.
func refuseWithout(offered bool) error {
	if !offered {
		return &remoteError{remoteNotAvailable, "not available for remote hosts"}
	}
	return nil
}
