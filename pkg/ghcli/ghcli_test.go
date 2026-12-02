package ghcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The test binary doubles as a fake gh: with GHCLI_FAKE_MODE set it records
// its argv in GHCLI_FAKE_LOG and answers as the mode says.
func TestMain(m *testing.M) {
	if mode := os.Getenv("GHCLI_FAKE_MODE"); mode != "" {
		if log := os.Getenv("GHCLI_FAKE_LOG"); log != "" {
			f, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err == nil {
				fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
				_ = f.Close()
			}
		}
		switch mode {
		case "active":
			fmt.Println(os.Getenv("GHCLI_FAKE_USER"))
		case "token":
			fmt.Println("gho_" + strings.Repeat("A", 36))
		case "nologin":
			fmt.Fprintln(os.Stderr, `could not find key "user"`)
			os.Exit(1)
		case "noisy":
			fmt.Println("someone")
			fmt.Println("oauth_token: gho_secret")
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestParseActiveUser(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"octocat\n", "octocat", true},
		{"Octo-Cat\r\n", "Octo-Cat", true},
		{"user_emu\n", "user_emu", true},
		{"  spaced  \n", "spaced", true},
		{"", "", false},
		{"\n", "", false},
		{"one\ntwo\n", "", false},
		{"-leading\n", "", false},
		{"has space\n", "", false},
		{"gho_" + strings.Repeat("a", 36) + "\n", "", false},
		{"ghp_short\n", "", false},
		{"github_pat_x\n", "", false},
		{strings.Repeat("a", 40) + "\n", "", false},
		{"\x1b[31mred\x1b[0m\n", "", false},
		{`could not find key "user"`, "", false},
	}
	for _, c := range cases {
		got, ok := ParseActiveUser([]byte(c.in))
		if got != c.want || ok != c.ok {
			t.Errorf("ParseActiveUser(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestValidHost(t *testing.T) {
	for _, h := range []string{"github.com", "ghe.example.org", "git.example.org:8443"} {
		if !ValidHost(h) {
			t.Errorf("ValidHost(%q) = false", h)
		}
	}
	for _, h := range []string{"", "-oProxy", "a b", "evil;rm", "a..b", "host\n", "https://github.com"} {
		if ValidHost(h) {
			t.Errorf("ValidHost(%q) = true", h)
		}
	}
}

func TestCompareIsCaseInsensitive(t *testing.T) {
	if c := Compare("github.com", "OctoCat", "octocat"); c.Mismatch {
		t.Errorf("same login in another case reported a mismatch: %+v", c)
	}
	c := Compare("github.com", "work-user", "octocat")
	if !c.Mismatch || c.Active != "work-user" || c.Username != "octocat" || c.Host != "github.com" {
		t.Errorf("Compare mismatch = %+v", c)
	}
	if c := Compare("github.com", "", "octocat"); c.Mismatch || c != (Check{}) {
		t.Errorf("unknown active login must be no check: %+v", c)
	}
}

// fakeGH points ActiveAccount at the test binary in the given mode and
// returns the file that records every argv it receives.
func fakeGH(t *testing.T, mode, user string) (string, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "argv.log")
	t.Setenv("GHCLI_FAKE_MODE", mode)
	t.Setenv("GHCLI_FAKE_USER", user)
	t.Setenv("GHCLI_FAKE_LOG", log)
	return exe, log
}

func TestActiveAccountRunsOnlyConfigGet(t *testing.T) {
	cases := []struct {
		mode, user, want string
		ok               bool
	}{
		{"active", "work-user", "work-user", true},
		{"token", "", "", false},
		{"nologin", "", "", false},
		{"noisy", "", "", false},
	}
	for _, c := range cases {
		t.Run(c.mode, func(t *testing.T) {
			gh, log := fakeGH(t, c.mode, c.user)
			got, ok := ActiveAccount(context.Background(), gh, "github.com")
			if got != c.want || ok != c.ok {
				t.Errorf("ActiveAccount = %q, %v; want %q, %v", got, ok, c.want, c.ok)
			}
			if strings.Contains(got, "gho_") {
				t.Errorf("a token left the parser: %q", got)
			}
			data, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			want := strings.Join(Args("github.com"), " ")
			if !slices.Equal(lines, []string{want}) {
				t.Errorf("gh ran %q, want exactly [%q]", lines, want)
			}
			for _, l := range lines {
				if strings.HasPrefix(l, "auth") {
					t.Errorf("gh auth subcommand ran: %q", l)
				}
			}
		})
	}
}

func TestActiveAccountRefusesBadInput(t *testing.T) {
	gh, log := fakeGH(t, "active", "someone")
	if _, ok := ActiveAccount(context.Background(), gh, "-oProxyCommand=x"); ok {
		t.Error("a host that looks like an option reached gh")
	}
	if _, ok := ActiveAccount(context.Background(), "", "github.com"); ok {
		t.Error("an empty gh path answered")
	}
	if _, ok := ActiveAccount(context.Background(), filepath.Join(t.TempDir(), "missing-gh"), "github.com"); ok {
		t.Error("a missing gh answered")
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Errorf("gh ran for refused input (log err %v)", err)
	}
}
