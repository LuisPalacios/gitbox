package credential

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// A lookup wraps ErrTokenNotConfigured only when the account definitely
// has no token: outside GCM, with no environment variable and no
// credential file. Its message stays the one callers knew.
func TestResolveTokenNotConfigured(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_TOKEN", "")
	acct := config.Account{Provider: "github", URL: "https://github.com", Username: "u", DefaultCredentialType: "token"}
	for _, key := range []string{"none", "gcm", "empty"} {
		t.Setenv(EnvVarName(key), "")
	}

	_, _, err := ResolveToken(acct, "none")
	if !errors.Is(err, ErrTokenNotConfigured) {
		t.Fatalf("no variable and no file: %v, want ErrTokenNotConfigured", err)
	}
	if !strings.HasPrefix(err.Error(), `token not found for account "none": checked env var`) {
		t.Errorf("the message changed: %q", err)
	}
	if _, _, err := ResolveAPIToken(config.Account{Provider: "gitea", URL: "https://git.example.org", Username: "u", DefaultCredentialType: "ssh"}, "none"); !errors.Is(err, ErrTokenNotConfigured) {
		t.Errorf("an SSH account with no token: %v, want ErrTokenNotConfigured", err)
	}

	gcm := acct
	gcm.DefaultCredentialType = "gcm"
	if _, _, err := ResolveToken(gcm, "gcm"); err == nil || errors.Is(err, ErrTokenNotConfigured) {
		t.Errorf("a GCM account: %v, want a failure that is not ErrTokenNotConfigured", err)
	}

	path := CredentialFilePath("empty")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveToken(acct, "empty"); err == nil || errors.Is(err, ErrTokenNotConfigured) {
		t.Errorf("an empty credential file: %v, want a failure that is not ErrTokenNotConfigured", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil { // a folder in its place cannot be read
		t.Fatal(err)
	}
	if _, _, err := ResolveToken(acct, "empty"); err == nil || errors.Is(err, ErrTokenNotConfigured) {
		t.Errorf("an unreadable credential file: %v, want a failure that is not ErrTokenNotConfigured", err)
	}
}
