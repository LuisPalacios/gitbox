package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Signing a commit (#550). Gitbox signs when the clone asks for it and the
// signature needs no input: a cached passphrase, a key in the agent, a key
// without a passphrase. Signing that needs input (a passphrase prompt, a
// PIN, a touch, a Touch ID dialog) is refused before the commit, so the
// window never waits on a dialog it does not show. The probe runs the
// clone's own signer with the arguments git uses, made non-interactive,
// without a terminal and under a short deadline.

// SigningState says whether a commit of the clone is signed and, when it
// is, whether the signature can be made without input.
type SigningState string

const (
	SigningOff        SigningState = ""
	SigningReady      SigningState = "ready"
	SigningNeedsInput SigningState = "needsInput"
)

// probeTimeout bounds one signing probe. A signer that waits for a touch
// or a dialog reaches it and counts as needing input.
var probeTimeout = 10 * time.Second

// probePayload is what the probe signs. It is never stored.
const probePayload = "gitbox signing probe\n"

// signProbe runs the signer program. It goes through the runner, so the
// probe gets the hidden console window, the environment policy, the output
// bound and the tree kill of every git command. Tests replace it.
var signProbe = func(ctx context.Context, program string, req Request) (Result, error) {
	return execRunner{bin: program}.Run(ctx, req)
}

// ProbeCommitSigning reports whether a commit in repoPath, made by id, is signed
// and whether the signature can be made without input.
func ProbeCommitSigning(ctx context.Context, repoPath string, id Identity) (SigningState, error) {
	on, err := configValue(ctx, repoPath, "--type=bool", "commit.gpgSign")
	if err != nil || on != "true" {
		return SigningOff, err
	}
	format, err := configValue(ctx, repoPath, "", "gpg.format")
	if err != nil {
		return "", err
	}
	format = strings.ToLower(format)
	key, err := configValue(ctx, repoPath, "", "user.signingKey")
	if err != nil {
		return "", err
	}
	var program string
	var args []string
	var cleanup func()
	switch format {
	case "", "openpgp":
		if program, err = signerProgram(ctx, repoPath, "gpg", "gpg.openpgp.program", "gpg.program"); err != nil {
			return "", err
		}
		if key == "" {
			key = id.Name + " <" + id.Email + ">"
		}
		args = []string{"--batch", "--no-tty", "--pinentry-mode", "error", "--status-fd=2", "-bsau", key}
	case "x509":
		if program, err = signerProgram(ctx, repoPath, "gpgsm", "gpg.x509.program"); err != nil {
			return "", err
		}
		if key == "" {
			key = id.Name + " <" + id.Email + ">"
		}
		args = []string{"--batch", "--pinentry-mode", "error", "--status-fd=2", "-bsau", key}
	case "ssh":
		if program, err = signerProgram(ctx, repoPath, "ssh-keygen", "gpg.ssh.program"); err != nil {
			return "", err
		}
		// Another signer, such as a password manager's, decides itself
		// whether it asks: it cannot be probed without asking.
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(program)), ".exe")
		if base != "ssh-keygen" || key == "" {
			return SigningNeedsInput, nil
		}
		args, cleanup = sshSignArgs(key)
		if args == nil {
			return SigningNeedsInput, nil
		}
		defer cleanup()
	default:
		return SigningNeedsInput, nil
	}
	path := lookProgram(program)
	if path == "" {
		return SigningNeedsInput, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	res, err := signProbe(probeCtx, path, Request{Dir: repoPath, Args: args, Stdin: strings.NewReader(probePayload),
		NoTTY: true, extraEnv: []string{"SSH_ASKPASS_REQUIRE=never"}, MaxOutput: 64 << 10})
	if ctx.Err() != nil {
		return "", newGitErrorContext(ctx, "commit", ctx.Err(), nil)
	}
	if err != nil || res.ExitCode != 0 {
		return SigningNeedsInput, nil
	}
	if format != "ssh" && !strings.Contains(string(res.Stderr), "SIG_CREATED") {
		return SigningNeedsInput, nil
	}
	return SigningReady, nil
}

// sshSignArgs are the arguments of ssh-keygen for key, as git builds them:
// a literal public key goes through a temporary file and the agent (-U).
// nil means the key cannot be used.
func sshSignArgs(key string) ([]string, func()) {
	literal, isLiteral := strings.CutPrefix(key, "key::")
	if !isLiteral && strings.HasPrefix(key, "ssh-") {
		literal, isLiteral = key, true
	}
	if !isLiteral {
		if rest, ok := strings.CutPrefix(key, "~/"); ok {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, nil
			}
			key = filepath.Join(home, rest)
		}
		return []string{"-Y", "sign", "-n", "git", "-f", key}, func() {}
	}
	file, err := os.CreateTemp("", "gitbox-signing-key-*")
	if err != nil {
		return nil, nil
	}
	_, err = file.WriteString(literal + "\n")
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	if err != nil {
		cleanup()
		return nil, nil
	}
	return []string{"-Y", "sign", "-n", "git", "-f", file.Name(), "-U"}, cleanup
}

// signerProgram is the program git would run to sign: the first key that
// is set, or fallback.
func signerProgram(ctx context.Context, repoPath, fallback string, keys ...string) (string, error) {
	for _, key := range keys {
		value, err := configValue(ctx, repoPath, "", key)
		if err != nil {
			return "", err
		}
		if value != "" {
			return value, nil
		}
	}
	return fallback, nil
}

// configValue reads one effective config value; "" when it is not set.
// typ is a --type option, or empty.
func configValue(ctx context.Context, repoPath, typ, key string) (string, error) {
	args := []string{"config"}
	if typ != "" {
		args = append(args, typ)
	}
	res, err := Default.Run(ctx, Request{Dir: repoPath, Args: append(args, "--get", key)})
	if err != nil {
		if res.ExitCode == 1 && ctx.Err() == nil {
			return "", nil
		}
		return "", failure(ctx, "config", err, res, res.Stderr)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

// lookProgram finds program on the PATH git itself runs with (Environ),
// which on macOS includes Homebrew even for an app started from Finder. A
// program given with a folder is used as it is. "" means not found.
func lookProgram(program string) string {
	if strings.ContainsAny(program, `/\`) {
		if executable(program) {
			return program
		}
		return ""
	}
	pathList := ""
	for _, kv := range Environ() {
		if name, value, ok := strings.Cut(kv, "="); ok && strings.EqualFold(name, "PATH") {
			pathList = value
		}
	}
	names := []string{program}
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(program), ".exe") {
		names = append(names, program+".exe")
	}
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" {
			continue
		}
		for _, name := range names {
			if candidate := filepath.Join(dir, name); executable(candidate) {
				return candidate
			}
		}
	}
	return ""
}

func executable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0
}
