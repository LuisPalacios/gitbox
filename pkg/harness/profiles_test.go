package harness

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizeProfiles(t *testing.T) {
	dir := t.TempDir()
	work := filepath.Join(dir, "claude-work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "codex-later")

	got, err := NormalizeProfiles(map[string]string{"claude": work + string(filepath.Separator), "codex": missing, "copilot": "  "})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"claude": work, "codex": missing}; !reflect.DeepEqual(got, want) {
		t.Errorf("NormalizeProfiles = %v, want %v", got, want)
	}
	if got, err := NormalizeProfiles(map[string]string{"claude": ""}); err != nil || got != nil {
		t.Errorf("all-empty profiles = %v, %v; want nil, nil", got, err)
	}

	bad := map[string]map[string]string{
		"relative":        {"claude": "claude-work"},
		"tilde":           {"claude": "~/claude-work"},
		"control":         {"claude": work + "\n"},
		"file":            {"claude": file},
		"unknown":         {"not-a-harness": work},
		"no variable":     {"aider": work},
		"display name":    {"Claude Code": work},
		"variable as key": {"CLAUDE_CONFIG_DIR": work},
	}
	for name, in := range bad {
		if _, err := NormalizeProfiles(in); !errors.Is(err, ErrProfileInvalid) {
			t.Errorf("%s: NormalizeProfiles(%v) err = %v, want ErrProfileInvalid", name, in, err)
		}
	}
}

func TestProfileIssues(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := ProfileIssues(map[string]string{
		"claude":  dir,
		"codex":   filepath.Join(dir, "gone"),
		"copilot": "relative",
		"vibe":    file,
		"unknown": dir,
	})
	want := map[string]ProfileIssue{"codex": IssueMissing, "copilot": IssueInvalid, "vibe": IssueInvalid, "unknown": IssueInvalid}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ProfileIssues = %v, want %v", got, want)
	}
	if got := ProfileIssues(nil); got != nil {
		t.Errorf("ProfileIssues(nil) = %v", got)
	}
}

func TestProfileFor(t *testing.T) {
	dir := t.TempDir()
	profiles := map[string]string{"claude": dir, "codex": "relative"}

	v, ok, err := ProfileFor(profiles, filepath.Join(dir, "bin", "claude"))
	if err != nil || !ok || v != (ProfileVar{Name: "CLAUDE_CONFIG_DIR", Folder: dir}) {
		t.Errorf("ProfileFor(claude) = %+v, %v, %v", v, ok, err)
	}
	if _, ok, err := ProfileFor(profiles, "copilot"); ok || err != nil {
		t.Errorf("a harness without a folder must leave the env unchanged: %v, %v", ok, err)
	}
	if _, ok, err := ProfileFor(nil, "claude"); ok || err != nil {
		t.Errorf("no profiles must leave the env unchanged: %v, %v", ok, err)
	}
	if _, ok, err := ProfileFor(profiles, "aider"); ok || err != nil {
		t.Errorf("a harness without a variable must leave the env unchanged: %v, %v", ok, err)
	}
	if _, _, err := ProfileFor(profiles, "codex"); !errors.Is(err, ErrProfileInvalid) {
		t.Errorf("a stored relative folder must refuse the launch, got %v", err)
	}
	// A missing folder still launches with the variable set.
	gone := filepath.Join(dir, "gone")
	if v, ok, err := ProfileFor(map[string]string{"claude": gone}, "claude"); err != nil || !ok || v.Folder != gone {
		t.Errorf("missing folder = %+v, %v, %v", v, ok, err)
	}
}
