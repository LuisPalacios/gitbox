package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

func TestSetTheme_PersistsAndValidates(t *testing.T) {
	a, cfgPath := newWorkspaceTestApp(t)

	for _, tc := range []struct{ choice, stored string }{
		{"dark", "dark"},
		{"light", "light"},
		{"system", ""},
	} {
		if err := a.SetTheme(tc.choice); err != nil {
			t.Fatalf("SetTheme(%s): %v", tc.choice, err)
		}
		reloaded, err := config.Load(cfgPath)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if reloaded.Global.Theme != tc.stored {
			t.Errorf("SetTheme(%s): persisted theme = %q, want %q", tc.choice, reloaded.Global.Theme, tc.stored)
		}
	}

	if err := a.SetTheme("dark"); err != nil {
		t.Fatalf("SetTheme(dark): %v", err)
	}
	if err := a.SetTheme("sepia"); err == nil {
		t.Error("SetTheme(sepia) = nil, want an error")
	}
	if a.cfg.Global.Theme != "dark" {
		t.Errorf("theme after a rejected value = %q, want dark", a.cfg.Global.Theme)
	}
}

// Onboarding finishes in InitRoot: a new install records its first root
// and writes no interface mode, since Simple mode is gone (#473).
func TestInitRoot_NewInstallWritesNoMode(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "gitbox.json")
	a := newTestApp(
		withCfg(&config.Config{Version: config.CurrentVersion, Accounts: map[string]config.Account{}, Sources: map[string]config.Source{}}),
		withCfgPath(cfgPath),
	)
	if err := a.InitRoot(filepath.Join(dir, "projects")); err != nil {
		t.Fatalf("InitRoot: %v", err)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "ui_mode") {
		t.Errorf("onboarding wrote ui_mode:\n%s", data)
	}
	if !strings.Contains(string(data), "projects") {
		t.Errorf("onboarding did not record the root:\n%s", data)
	}
}
