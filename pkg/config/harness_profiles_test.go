package config

import (
	"bytes"
	"strings"
	"testing"
)

const harnessProfilesJSON = `{
    "version": 6,
    "global": {"roots": ["~/git"]},
    "accounts": {
        "work": {"provider": "github", "url": "https://github.com", "username": "w", "name": "W", "email": "w@example.com", "harness_profiles": {"claude": "/Users/me/.claude-work", "codex": "/Users/me/.codex-work"}},
        "plain": {"provider": "gitea", "url": "https://git.example.org", "username": "u", "name": "U", "email": "u@example.com"}
    },
    "sources": {}
}`

// harness_profiles is optional (#520): it loads, clones and saves as
// written, and an account without it saves without the key.
func TestAccountHarnessProfilesRoundTrip(t *testing.T) {
	cfg, err := Parse([]byte(harnessProfilesJSON))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Accounts["work"].HarnessProfiles["claude"]; got != "/Users/me/.claude-work" {
		t.Fatalf("claude profile = %q", got)
	}
	if got := cfg.Accounts["plain"].HarnessProfiles; got != nil {
		t.Fatalf("an account without the key reads %v, want nil", got)
	}
	clone, err := cfg.Clone()
	if err != nil {
		t.Fatal(err)
	}
	clone.Accounts["work"].HarnessProfiles["claude"] = "/elsewhere"
	if cfg.Accounts["work"].HarnessProfiles["claude"] != "/Users/me/.claude-work" {
		t.Fatal("Clone shares the profiles map with the original")
	}
	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), `"harness_profiles"`); n != 1 {
		t.Fatalf("saved %d harness_profiles keys, want only the work account's:\n%s", n, data)
	}
}

// A config without profiles saves exactly as before: the new key adds no
// member and no version bump.
func TestConfigWithoutHarnessProfilesUnchanged(t *testing.T) {
	cfg, err := Parse([]byte(strings.Replace(harnessProfilesJSON, `, "harness_profiles": {"claude": "/Users/me/.claude-work", "codex": "/Users/me/.codex-work"}`, "", 1)))
	if err != nil {
		t.Fatal(err)
	}
	first, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(first, []byte("harness_profiles")) {
		t.Fatalf("a config without profiles saved the key:\n%s", first)
	}
	again, err := Parse(first)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Marshal(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) || again.Version != CurrentVersion {
		t.Fatalf("round trip changed the file or the version (%d)", again.Version)
	}
}
