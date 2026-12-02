package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/harness"
	"github.com/LuisPalacios/gitbox/pkg/launch"
	"github.com/LuisPalacios/gitbox/pkg/remote"
	"github.com/LuisPalacios/gitbox/pkg/terminals"
)

// The local launches of a remote window (#243). The folder belongs to the
// host and comes from its server, which this window does not trust; the
// launch runs on this computer. An editor that opens remote folders gets
// --remote ssh-remote+<alias> <folder>; a terminal profile or an AI harness
// gets a local terminal that runs ssh -t <alias> into the folder. Nothing
// of the host reaches a shell unquoted: pkg/remote validates the folder,
// quotes it for the host's login shell and builds every local layer.
//
// What has no local equivalent (the file manager, the account folder, the
// host's config file) is disabled with not_available_remote.

const (
	// remoteNotAvailable: the action has no remote equivalent.
	remoteNotAvailable remoteCode = "not_available_remote"
	// remoteEditorUnsupported: the editor chosen for a remote is not one
	// that opens remote folders (#287).
	remoteEditorUnsupported remoteCode = "remote_editor_unsupported"
	// remoteEditorNotChosen: the remote has another editor chosen (#287).
	remoteEditorNotChosen remoteCode = "remote_editor_not_chosen"
)

var (
	errProfileRequired   = errors.New("profile id is required")
	errNoTerminalProfile = errors.New("configure a terminal profile first (Settings → Terminals → Manager)")
)

// remoteTarget is where a remote window's launches go: the alias of this
// window, which is the local remotes list's and never the server's, the
// host's system and the quoting family of its login shell.
type remoteTarget struct {
	alias  string
	hostOS string
	family remote.Family
}

func (a *sessionAPI) remoteTarget() (remoteTarget, error) {
	s := a.s.remote
	backend, ok := a.be().(*RemoteBackend)
	if s == nil || !ok || backend.current() == nil {
		return remoteTarget{}, &remoteError{remoteNotConnected, "not connected to the remote"}
	}
	if _, ok := findRemote(a.clientPrefs().Get().Remotes, s.alias); !ok || !remote.ValidAlias(s.alias) {
		return remoteTarget{}, &remoteError{remoteUnknownAlias, "this remote is no longer configured on this computer"}
	}
	s.mu.Lock()
	probe := s.probe
	s.mu.Unlock()
	t := remoteTarget{alias: s.alias, hostOS: probe.OS, family: remote.ShellFamily(probe.Shell)}
	if t.hostOS == "" {
		t.hostOS = backend.Hello().OS
	}
	return t, nil
}

// remoteClientOS is the system of this computer as the remote terminal
// launch sees it. Tests set it to take the Windows branch on any host.
var remoteClientOS = runtime.GOOS

// remoteSpawn starts what a remote launch built. Tests replace it to see
// the launch without starting anything.
var remoteSpawn = spawnRemote

// remoteSpawnSpec is one remote launch, in one of three shapes.
type remoteSpawnSpec struct {
	// Console is ssh's argv on a Windows client: a console of its own.
	Console []string
	// Editor is an editor's argv.
	Editor []string
	// Terminal is a terminal emulator on macOS or Linux, or an argv-safe
	// one on Windows (terminals.ProgramArgvSafe).
	Terminal terminals.Launch
	// Dir is the local working folder of the terminal.
	Dir string
}

func spawnRemote(s remoteSpawnSpec) error {
	switch {
	case len(s.Console) > 0:
		return remote.StartConsole(s.Console, s.Dir, sanitizeWindowsTerminalEnv(git.Environ()))
	case len(s.Editor) > 0:
		return startEditor(s.Editor)
	}
	return runLaunch(s.Dir, s.Terminal)
}

// prefsGlobal is the global block of this computer's client preferences:
// its editors, terminal apps, shells and profiles.
func (a *App) prefsGlobal() config.GlobalConfig {
	scratch := &config.Config{}
	config.ApplyPrefs(scratch, a.clientPrefs().Get())
	return scratch.Global
}

// openRemoteEditor opens dir of the host in an editor that supports remote
// folders.
func (a *sessionAPI) openRemoteEditor(dir, command string) error {
	t, err := a.remoteTarget()
	if err != nil {
		return err
	}
	if e, ok := findRemote(a.clientPrefs().Get().Remotes, t.alias); ok && e.Editor != "" && remote.EditorName(command) != e.Editor {
		return &remoteError{remoteEditorNotChosen, "this remote opens folders in another editor"}
	}
	if err := remote.ValidateRemotePath(t.hostOS, dir); err != nil {
		return err
	}
	argv, err := remote.EditorArgv(command, t.alias, dir)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// VS Code's code.cmd is a batch file: cmd.exe parses the folder.
		if resolved, err := lookPathWithBrewPATH(command); err == nil {
			argv[0] = resolved
		}
		if remote.IsBatchFile(argv[0]) {
			if err := remote.CheckBatchArgs(argv[1:]); err != nil {
				return err
			}
		}
	}
	return remoteSpawn(remoteSpawnSpec{Editor: argv})
}

// openRemoteTerminal opens a local terminal that runs ssh -t into dir of
// the host, then program there, or the login shell when program is empty.
//
// On macOS and Linux the terminal profile's app runs ssh as its own
// program (terminals.ResolveProgramLaunch). On a Windows client only a
// terminal that takes its program as argv does (WezTerm, Alacritty with
// their catalog template: terminals.ProgramArgvSafe, #286); every other
// profile starts ssh.exe in a console of its own (remote.StartConsole),
// because Windows Terminal, cmd.exe and the other launchers re-parse a
// command line.
//
// env are variables for program alone, the host's harness profile (#520);
// they travel inside the remote command, quoted for the host's shell.
func (a *sessionAPI) openRemoteTerminal(dir, profileID string, env []launch.EnvVar, program []string) error {
	t, err := a.remoteTarget()
	if err != nil {
		return err
	}
	if err := remote.ValidateRemotePath(t.hostOS, dir); err != nil {
		return err
	}
	cmdline, err := remote.RemoteCommand(t.family, dir, env, program)
	if err != nil {
		return err
	}
	ssh, err := remote.SSHPath(remote.Options{})
	if err != nil {
		return err
	}
	argv, err := remote.TerminalArgv(ssh, t.alias, cmdline)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	global := a.shell.prefsGlobal()
	if remoteClientOS == "windows" && (profileID == "" || !terminals.ProgramArgvSafe(global, profileID, remoteClientOS)) {
		return remoteSpawn(remoteSpawnSpec{Console: argv, Dir: home})
	}
	if profileID == "" {
		return errProfileRequired
	}
	l, err := terminals.ResolveProgramLaunch(terminals.LaunchRequest{
		Global:    global,
		ProfileID: profileID,
		Path:      home,
		GOOS:      remoteClientOS,
	}, argv, remote.LocalShellLine(os.Getenv("SHELL"), argv))
	if err != nil {
		return err
	}
	return remoteSpawn(remoteSpawnSpec{Terminal: l, Dir: home})
}

// openRemoteHarness runs an AI harness of the catalog in dir of the host,
// in a terminal of the default profile, with the account's harness profile
// of the host's config when it has one (#520).
func (a *sessionAPI) openRemoteHarness(accountKey, dir, command string, args []string) error {
	cmd, ok := harness.RemoteCommand(command, args)
	if !ok {
		return &remote.Error{Code: remote.CodeHarnessNotAllowed, Detail: "only an AI harness of the catalog runs on a remote host"}
	}
	env, err := a.remoteHarnessEnv(accountKey, cmd)
	if err != nil {
		return err
	}
	profileID := ""
	if p, ok := terminals.DefaultLaunchProfile(a.shell.prefsGlobal()); ok {
		profileID = p.ID
	} else if remoteClientOS != "windows" {
		// A Windows client falls back to a console of its own.
		return errNoTerminalProfile
	}
	return a.openRemoteTerminal(dir, profileID, env, []string{cmd})
}

// remoteHarnessEnv reads the account's harness profile from the host's
// config. The host is not trusted: the variable comes from this build's
// catalog, never from the host, and the folder must be an absolute path of
// the host with no control character. An empty accountKey has none.
func (a *sessionAPI) remoteHarnessEnv(accountKey, command string) ([]launch.EnvVar, error) {
	if accountKey == "" {
		return nil, nil
	}
	cfg, err := a.be().GetConfig()
	if err != nil {
		return nil, err
	}
	acct, ok := cfg.Accounts[accountKey]
	if !ok {
		return nil, fmt.Errorf("account %q not found", accountKey)
	}
	tool, folder, ok := harness.ProfileEntry(acct.HarnessProfiles, command)
	if !ok {
		return nil, nil
	}
	t, err := a.remoteTarget()
	if err != nil {
		return nil, err
	}
	if err := remote.ValidateRemotePath(t.hostOS, folder); err != nil {
		return nil, err
	}
	return []launch.EnvVar{{Name: tool.ConfigDirVar, Value: folder}}, nil
}

// remoteAccountFolder asks the host for an account's folder.
func (a *sessionAPI) remoteAccountFolder(accountKey string) (string, error) {
	return a.be().AccountFolder(accountKey)
}
