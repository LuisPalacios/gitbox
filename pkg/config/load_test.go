package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadWithRepair_DanglingMirrorNoLongerBlocks covers the issue #60
// scenario after v6: a mirror whose accounts no longer exist used to fail
// strict Load and need a repair. The mirrors section is now dropped on load,
// so both loaders accept the file and LoadWithRepair reports no repair.
func TestLoadWithRepair_DanglingMirrorNoLongerBlocks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gitbox.json")
	content := `{
    "version": 5,
    "global": {"roots": ["~/00.git"]},
    "accounts": {
        "a1": {"provider": "github", "url": "https://github.com", "username": "u", "name": "N", "email": "e@e"},
        "a2": {"provider": "github", "url": "https://github.com", "username": "u", "name": "N", "email": "e@e"}
    },
    "sources": {
        "a1": {"account": "a1", "repos": {}}
    },
    "mirrors": {
        "m1": {"account_src": "ghost1", "account_dst": "ghost2", "repos": {"org/r": {"direction": "bad", "origin": "src"}}}
    }
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if _, err := Load(path); err != nil {
		t.Fatalf("strict Load rejected a file whose only problem is its mirrors: %v", err)
	}
	cfg, repairs, err := LoadWithRepair(path)
	if err != nil {
		t.Fatalf("LoadWithRepair: %v", err)
	}
	if len(repairs) != 0 {
		t.Errorf("repairs = %+v, want none", repairs)
	}
	if len(cfg.Accounts) != 2 || len(cfg.Sources) != 1 {
		t.Errorf("accounts %d, sources %d, want 2 and 1", len(cfg.Accounts), len(cfg.Sources))
	}
}

func TestLoadWithRepair_NoRepairNeeded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gitbox.json")
	content := `{
    "version": 2,
    "global": {"folder": "~/00.git"},
    "accounts": {
        "a1": {"provider": "github", "url": "https://github.com", "username": "u", "name": "N", "email": "e@e"}
    },
    "sources": {
        "a1": {"account": "a1", "repos": {}}
    }
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, repairs, err := LoadWithRepair(path)
	if err != nil {
		t.Fatalf("LoadWithRepair: %v", err)
	}
	if len(repairs) != 0 {
		t.Errorf("repairs = %d, want 0", len(repairs))
	}
	if len(cfg.Accounts) != 1 {
		t.Errorf("accounts = %d, want 1", len(cfg.Accounts))
	}
}

func TestLoadWithRepair_UnrecoverableError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gitbox.json")
	// Missing global.folder is a strict validation failure and not a repair
	// target — LoadWithRepair must surface the error.
	content := `{
    "version": 2,
    "global": {},
    "accounts": {},
    "sources": {}
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, _, err := LoadWithRepair(path)
	if err == nil {
		t.Fatal("expected error for missing global.folder")
	}
	if !strings.Contains(err.Error(), "folder") {
		t.Errorf("error = %v, want folder mention", err)
	}
}

func TestLoadWithRepair_DanglingSourceNotRepaired(t *testing.T) {
	// A source pointing to an unknown account is deliberately NOT auto-repaired
	// — dropping the source would silently discard clone-folder configuration.
	// Surface the error so the user decides.
	dir := t.TempDir()
	path := filepath.Join(dir, "gitbox.json")
	content := `{
    "version": 2,
    "global": {"folder": "~/00.git"},
    "accounts": {
        "a1": {"provider": "github", "url": "https://github.com", "username": "u", "name": "N", "email": "e@e"}
    },
    "sources": {
        "ghost-src": {"account": "ghost", "repos": {}}
    }
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, _, err := LoadWithRepair(path)
	if err == nil {
		t.Fatal("expected error for dangling source ref")
	}
}
