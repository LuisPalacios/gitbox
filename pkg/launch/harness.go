package launch

import (
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// TemplateAcceptsCommand reports whether a terminal args template can host a
// command: it must carry at least one shell token or the {command} token.
// Templates like macOS `open -a Warp {path}` have neither, so a harness has
// nowhere to go and the caller must refuse the launch instead of silently
// opening a plain terminal.
func TemplateAcceptsCommand(tmpl []string) bool {
	for _, a := range tmpl {
		switch a {
		case TokenShellCommand, TokenShellArgs, TokenCommand:
			return true
		}
	}
	return false
}

// TemplateHasToken reports whether tmpl contains the whole-arg token.
func TemplateHasToken(tmpl []string, token string) bool {
	return slices.Contains(tmpl, token)
}

// shellFamily classifies a shell binary by its basename so HarnessInShell
// can pick the right "run this, then stay interactive" syntax.
type shellFamily int

const (
	familyPOSIX      shellFamily = iota // bash, zsh, sh, dash, ksh, git-bash …
	familyPowerShell                    // pwsh, powershell
	familyCmd                           // cmd
	familyFish                          // fish
	familyWSL                           // wsl launcher (harness runs inside the distro)
)

// baseName returns the last path element of p, splitting on both '/' and
// '\' so Windows paths classify correctly on any host (tests run on Linux
// too), lowercased with a trailing .exe stripped.
func baseName(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	b := strings.ToLower(p[i+1:])
	return strings.TrimSuffix(b, ".exe")
}

func classifyShell(shellCommand string) shellFamily {
	switch baseName(shellCommand) {
	case "pwsh", "powershell":
		return familyPowerShell
	case "cmd":
		return familyCmd
	case "fish":
		return familyFish
	case "wsl":
		return familyWSL
	}
	return familyPOSIX
}

// HarnessInShell returns the shell command + args that run harnessArgv
// inside the given shell and leave an interactive shell behind when the
// harness exits. Running through the shell (rather than handing the harness
// binary straight to the terminal) keeps the user's rc files — nvm/npm PATH
// on macOS and Linux, Git Bash PATH on Windows — which is where most
// harness CLIs actually live.
//
// Per family:
//
//   - PowerShell: `-NoExit -EncodedCommand <base64 UTF-16LE>` of
//     `& '<cmd>' '<arg>'…`. The encoded form survives Windows Terminal's
//     argv rebuild and the cmd.exe `start` wrapper without any quoting.
//   - cmd: `/K <cmd> <args>` as separate argv items (Go quotes items with
//     spaces; cmd.exe keeps a single quoted pair intact).
//   - fish: `-C '<cmd> <args>'` — fish runs -C before going interactive.
//   - wsl: `-- sh -lc '<cmd> <args>; exec "${SHELL:-sh}" -l'` after the
//     existing distro args.
//   - everything else (bash, zsh, sh, dash, ksh, git-bash): shell args plus
//     `-i` (if absent) and `-c '<cmd> <args>; exec <shell> <shell args>'`.
//
// On Windows, POSIX-family shells cannot run an npm `.cmd` shim, so Git Bash
// receives shims by bare name (npm installs an extensionless sh shim on the
// same PATH) and other paths with forward slashes; WSL always gets the bare
// name. Native Windows shells get the command verbatim (normally the
// resolved full path). See harnessCommandFor.
//
// env are variables set for the harness (#520): the per-account config
// folder of an AI harness. They are set in the shell that runs the harness,
// so they also stay set in the shell left behind when the harness exits,
// and a harness run again there keeps them. A terminal launched through
// AppleScript, Windows Terminal or `cmd /C start` does not inherit gitbox's
// environment, so the variables travel in the shell's own command, never as
// the process environment alone:
//
//   - POSIX: export N='v'; before the harness.
//   - fish: set -gx N 'v'; before the harness.
//   - PowerShell: $env:N = 'v'; before the call, inside the encoded command.
//   - cmd: set N=v&& before the harness, with no space before the &&, so
//     the value gets no trailing space (cmdSetWords). A value cmd.exe or
//     Windows Terminal would read differently is refused.
//   - wsl: export N="$(wslpath -u 'v')"; so a Windows folder reaches the
//     Linux harness as a path of the distro.
//
// Empty env adds nothing. An invalid name, a value with a control
// character, or one the shell cannot carry is an error.
func HarnessInShell(shellCommand string, shellArgs []string, env []EnvVar, harnessArgv []string, goos string) (string, []string, error) {
	env, err := sortedEnv(env)
	if err != nil {
		return "", nil, err
	}
	fam := classifyShell(shellCommand)
	harness := append([]string(nil), harnessArgv...)
	if len(harness) > 0 {
		harness[0] = harnessCommandFor(harness[0], fam, goos)
	}
	base := append([]string(nil), shellArgs...)

	switch fam {
	case familyPowerShell:
		var pre strings.Builder
		for _, e := range env {
			pre.WriteString("$env:" + e.Name + " = " + psQuote(e.Value) + "; ")
		}
		return shellCommand, append(base, "-NoExit", "-EncodedCommand", psEncode(pre.String()+psInvocation(harness))), nil
	case familyCmd:
		args := append(base, "/K")
		for _, e := range env {
			words, err := cmdSetWords(e)
			if err != nil {
				return "", nil, err
			}
			args = append(args, words...)
		}
		return shellCommand, append(args, harness...), nil
	case familyFish:
		var pre strings.Builder
		for _, e := range env {
			pre.WriteString("set -gx " + e.Name + " " + fishQuote(e.Value) + "; ")
		}
		return shellCommand, append(base, "-C", pre.String()+JoinPOSIX(harness)), nil
	case familyWSL:
		var pre strings.Builder
		for _, e := range env {
			pre.WriteString("export " + e.Name + `="$(wslpath -u ` + ShellQuotePOSIX(e.Value) + `)"; `)
		}
		script := pre.String() + JoinPOSIX(harness) + `; exec "${SHELL:-sh}" -l`
		return shellCommand, append(base, "--", "sh", "-lc", script), nil
	}

	// POSIX default.
	interactive := false
	for _, a := range base {
		if a == "-i" || (strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "i")) {
			interactive = true
			break
		}
	}
	args := base
	if !interactive {
		args = append(args, "-i")
	}
	relaunch := append([]string{shellCommand}, base...)
	script := posixExports(env) + JoinPOSIX(harness) + "; exec " + JoinPOSIX(relaunch)
	return shellCommand, append(args, "-c", script), nil
}

// harnessCommandFor adapts the stored harness command to the shell that will
// run it. Native Windows shells (pwsh, powershell, cmd) and every non-Windows
// host get it verbatim. On Windows:
//
//   - WSL always gets the bare name (`claude`): a Windows path is meaningless
//     inside the distro, and the harness is resolved on the distro's PATH.
//   - Git Bash / MSYS shells get npm `.cmd`/`.bat`/`.ps1` shims by bare name
//     (bash cannot exec them, and npm also installs an extensionless sh shim
//     on the same PATH). Any other path is kept but with forward slashes,
//     which MSYS bash accepts (`C:/Users/me/.local/bin/claude.exe`).
func harnessCommandFor(command string, fam shellFamily, goos string) string {
	if goos != "windows" {
		return command
	}
	if fam == familyPowerShell || fam == familyCmd {
		return command
	}
	if fam == familyWSL {
		return bareCommandName(command)
	}
	if hasShimExt(command) {
		return bareCommandName(command)
	}
	return strings.ReplaceAll(command, `\`, "/")
}

// bareCommandName strips directories and a Windows extension.
func bareCommandName(command string) string {
	b := baseName(command) // already lowercases + trims .exe
	for _, ext := range []string{".cmd", ".bat", ".ps1"} {
		b = strings.TrimSuffix(b, ext)
	}
	return b
}

func hasShimExt(s string) bool {
	l := strings.ToLower(s)
	return strings.HasSuffix(l, ".cmd") || strings.HasSuffix(l, ".bat") || strings.HasSuffix(l, ".ps1")
}

// psQuote wraps s in PowerShell single quotes, doubling embedded ones.
func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// psInvocation renders `& '<cmd>' '<arg>'…` — the call operator form that
// accepts paths with spaces and never reinterprets arguments.
func psInvocation(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	parts := make([]string, 0, 1+len(argv))
	parts = append(parts, "&")
	for _, a := range argv {
		parts = append(parts, psQuote(a))
	}
	return strings.Join(parts, " ")
}

// psEncode produces the -EncodedCommand payload: base64 of the script in
// UTF-16LE, which is what both Windows PowerShell 5 and pwsh 7 expect.
func psEncode(script string) string {
	u := utf16.Encode([]rune(script))
	buf := make([]byte, 0, len(u)*2)
	for _, c := range u {
		buf = append(buf, byte(c), byte(c>>8))
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// PSDecode is the inverse of the -EncodedCommand encoding. Exposed for tests
// and diagnostics only.
func PSDecode(encoded string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	u := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		u = append(u, uint16(raw[i])|uint16(raw[i+1])<<8)
	}
	return string(utf16.Decode(u)), nil
}

// EnvVar is one variable a harness launch sets (#520).
type EnvVar struct {
	Name  string
	Value string
}

// ErrEnvNotCarried: a variable cannot travel safely in the shell command
// that launches the harness: an invalid name, a control character, or a
// character the shell would interpret.
var ErrEnvNotCarried = errors.New("the launch cannot carry this harness configuration folder safely")

// envNameRE is a portable environment variable name.
var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// cmdUnsafe are the characters cmd.exe interprets in an unquoted word, and
// those it interprets even inside double quotes, plus the ; that Windows
// Terminal reads as the end of its command.
const cmdUnsafe = "%!\"^&|<>();\t"

// cmdSetWords renders `set N=v&&` as argv words that reach cmd.exe /K
// exactly as written, whatever carries them (#520):
//
//   - No word holds a space, a tab or a quote, so Go's syscall.EscapeArg
//     leaves each one bare: it would otherwise wrap it in quotes and write
//     an inner quote as \", which cmd.exe does not understand. A value
//     with spaces is split at them into several words; joined back with
//     one space each, they rebuild the value.
//   - The && is glued to the last word: `set N=v && x` would set N to "v "
//     with a trailing space.
//   - The value holds none of cmdUnsafe, so cmd.exe has nothing to expand
//     or split in it, and Windows Terminal no ; to cut its command at.
//
// A value that starts or ends with a space or holds two in a row cannot be
// rebuilt this way and is refused. This form is for a shell a terminal app
// runs (Windows Terminal, WezTerm, …); a bare cmd.exe profile, which
// gitbox starts through an outer `cmd /C start`, gets its variables as
// process environment instead (ProcessEnv), so no && meets the outer cmd.
func cmdSetWords(e EnvVar) ([]string, error) {
	v := e.Value
	if strings.ContainsAny(v, cmdUnsafe) || strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ") || strings.Contains(v, "  ") {
		return nil, ErrEnvNotCarried
	}
	words := strings.Split(e.Name+"="+v, " ")
	words[len(words)-1] += "&&"
	return append([]string{"set"}, words...), nil
}

// ProcessEnv returns env as the process environment of a shell gitbox
// starts itself, a bare-shell profile (#520). That shell inherits the
// environment, so no value has to cross a command line: on Windows the
// launch goes through an outer `cmd /C start`, which would expand % and
// act on & | < > ^ before the shell ever ran. WSL passes a Windows
// variable into the distro only when WSLENV names it; /p translates the
// folder into a path of the distro. wslenv is the current WSLENV.
func ProcessEnv(shellCommand string, env []EnvVar, wslenv string) (map[string]string, error) {
	env, err := sortedEnv(env)
	if err != nil || len(env) == 0 {
		return nil, err
	}
	out := make(map[string]string, len(env)+1)
	var shared []string
	for _, e := range env {
		out[e.Name] = e.Value
		shared = append(shared, e.Name+"/p")
	}
	if classifyShell(shellCommand) == familyWSL {
		if wslenv != "" {
			shared = append([]string{wslenv}, shared...)
		}
		out["WSLENV"] = strings.Join(shared, ":")
	}
	return out, nil
}

// sortedEnv checks env and returns a copy sorted by name, so the command a
// launch builds is the same every time.
func sortedEnv(env []EnvVar) ([]EnvVar, error) {
	if len(env) == 0 {
		return nil, nil
	}
	out := slices.Clone(env)
	for _, e := range out {
		if !envNameRE.MatchString(e.Name) || e.Value == "" || strings.ContainsAny(e.Value, "\x00\r\n") {
			return nil, ErrEnvNotCarried
		}
	}
	slices.SortFunc(out, func(a, b EnvVar) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// posixExports renders env as `export N='v'; …` for a POSIX shell.
func posixExports(env []EnvVar) string {
	var b strings.Builder
	for _, e := range env {
		b.WriteString("export " + e.Name + "=" + ShellQuotePOSIX(e.Value) + "; ")
	}
	return b.String()
}

// fishQuote quotes s as one word for fish, whose single quotes take \\ and
// \' as escapes.
func fishQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return "'" + s + "'"
}
