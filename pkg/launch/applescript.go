package launch

import (
	"fmt"
	"strings"
)

// ShellQuotePOSIX wraps s in single quotes for POSIX shells, escaping any
// embedded single quotes. Suitable for building a shell command line that
// gets passed to `sh -c` or an AppleScript `do script`.
func ShellQuotePOSIX(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// JoinPOSIX renders argv as one POSIX shell command line, quoting every
// element. Used when a terminal template offers a single string slot for the
// shell (tilda --command, guake -e) and the whole shell invocation has to
// travel as one argument the terminal word-splits itself.
func JoinPOSIX(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = ShellQuotePOSIX(a)
	}
	return strings.Join(quoted, " ")
}

// AppleScriptEscape escapes a string for embedding in an AppleScript
// double-quoted string literal. Backslashes and double quotes get prefixed
// with a backslash.
func AppleScriptEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// MacHarnessShellLine returns the shell command line that osascript will
// `do script` (Terminal.app) or `write text` (iTerm). It cd's into the
// target path and then execs the harness argv — everything POSIX-quoted so
// paths with spaces and unicode round-trip safely.
//
// env are variables for the harness alone (#520): `cd '<path>' && env
// N='v' '<cmd>' …`. The login shell of Terminal.app or iTerm is the user's,
// so the variables go through env(1), which every shell runs the same way,
// instead of shell syntax.
func MacHarnessShellLine(path string, env []EnvVar, harnessArgv []string) (string, error) {
	env, err := sortedEnv(env)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, 1+len(harnessArgv))
	parts = append(parts, "cd "+ShellQuotePOSIX(path))
	if len(harnessArgv) > 0 {
		run := JoinPOSIX(harnessArgv)
		if len(env) > 0 {
			words := make([]string, 0, 1+len(env))
			words = append(words, "env")
			for _, e := range env {
				words = append(words, e.Name+"="+ShellQuotePOSIX(e.Value))
			}
			run = strings.Join(words, " ") + " " + run
		}
		parts = append(parts, run)
	}
	return strings.Join(parts, " && "), nil
}

// MacAppleScript returns the AppleScript source that launches the harness,
// with env, inside the named Terminal-family app. For Terminal.app a plain
// `do script` (which opens a new window with the command running); for
// iTerm, create a fresh window with the default profile and write the
// command to its current session. Returns "" for any other app name.
func MacAppleScript(appName, path string, env []EnvVar, harnessArgv []string) (string, error) {
	line, err := MacHarnessShellLine(path, env, harnessArgv)
	if err != nil {
		return "", err
	}
	return MacAppleScriptLine(appName, line), nil
}

// MacAppleScriptLine returns the AppleScript source that runs one shell
// command line in a new window of the named Terminal-family app, escaped as
// an AppleScript string literal. A remote terminal (#243) passes its own
// line, quoted for my local login shell. Returns "" for any other app name.
func MacAppleScriptLine(appName, line string) string {
	escaped := AppleScriptEscape(line)
	switch appName {
	case "Terminal":
		return fmt.Sprintf(`tell application "Terminal"
    activate
    do script "%s"
end tell`, escaped)
	case "iTerm":
		// iTerm's `create window with default profile` returns before the
		// session is ready to accept `write text` — with no delay the window
		// opens but the command silently drops. A small delay gives iTerm
		// time to finish initializing the session; `current session of
		// current window` then resolves to the just-created session. This
		// is the pattern that works across iTerm 3.x versions; the
		// apparently-cleaner "nested tell (create window …)" form races.
		return fmt.Sprintf(`tell application "iTerm"
    activate
    create window with default profile
    delay 0.3
    tell current session of current window
        write text "%s"
    end tell
end tell`, escaped)
	}
	return ""
}
