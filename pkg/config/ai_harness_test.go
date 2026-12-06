package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAIHarnessEntryRoundTripsSourceAndMissing(t *testing.T) {
	in := AIHarnessEntry{
		Name:    "Codex CLI",
		Command: "/opt/homebrew/bin/codex",
		Args:    []string{"--model", "x"},
		Source:  "detected",
		Missing: true,
		Default: true,
		Hidden:  true,
	}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"source":"detected"`, `"missing":true`, `"default":true`, `"hidden":true`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("serialized entry missing %s: %s", want, raw)
		}
	}
	var out AIHarnessEntry
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip mismatch:\n in=%+v\nout=%+v", in, out)
	}
}

func TestAIHarnessEntryOmitsZeroSourceAndMissing(t *testing.T) {
	raw, err := json.Marshal(AIHarnessEntry{Name: "Claude Code", Command: "claude"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, unwanted := range []string{`"source"`, `"missing"`, `"default"`, `"hidden"`} {
		if strings.Contains(string(raw), unwanted) {
			t.Errorf("zero-value %s must be omitted so old configs stay byte-identical: %s", unwanted, raw)
		}
	}
}

// A config written before default and hidden existed loads with no
// migration and saves without the new keys (#608).
func TestConfigWithoutHarnessFlagsSavesUnchanged(t *testing.T) {
	const src = `{
    "version": 6,
    "global": {"roots": ["~/git"], "ai_harnesses": [
        {"name": "Claude Code", "command": "claude", "source": "detected"},
        {"name": "Codex CLI", "command": "codex", "source": "detected", "missing": true}
    ]},
    "accounts": {},
    "sources": {}
}`
	cfg, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	first, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(first), `"default"`) || strings.Contains(string(first), `"hidden"`) {
		t.Fatalf("a config without the flags saved them:\n%s", first)
	}
	again, err := Parse(first)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Marshal(again)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) || again.Version != CurrentVersion {
		t.Fatalf("round trip changed the file or the version (%d)", again.Version)
	}
}
