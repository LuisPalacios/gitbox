package config

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// globalKeyClass classifies every global key as client or domain (#236).
// TestStripClientPrefs fails when GlobalConfig gains a key with no row here.
var globalKeyClass = map[string]string{
	"roots":                  "domain",
	"nested_scan_depth":      "domain",
	"ignored_clones":         "domain",
	"language":               "client",
	"periodic_sync":          "client",
	"window":                 "client",
	"show_pull_plan":         "client",
	"theme":                  "client",
	"collapsed":              "split", // sidebar is client, the rest is domain
	"credential_ssh":         "domain",
	"credential_gcm":         "domain",
	"credential_token":       "domain",
	"editors":                "client",
	"ai_harnesses":           "domain",
	"terminals":              "client",
	"terminal_apps":          "client",
	"shells":                 "client",
	"terminal_profiles":      "client",
	"pr_badges_enabled":      "domain",
	"pr_include_drafts":      "domain",
	"check_global_gitignore": "domain",
	"remotes":                "client",
	"remote_tint":            "client",
	"local":                  "client",
	"session_view":           "client",
	"clone_layout":           "client",
	"clone_split":            "client",
	"history_detail":         "client",
	"open_sessions":          "client",
}

func fullPrefs() ClientPrefs {
	return ClientPrefs{
		Theme:            "dark",
		Language:         "es",
		ShowPullPlan:     new(false),
		Window:           &WindowState{X: 1, Y: 2, Width: 900, Height: 700},
		SidebarCollapsed: true,
		Editors:          []EditorEntry{{Name: "VS Code", Command: "/usr/bin/code"}},
		Terminals:        []TerminalEntry{{Name: "Legacy", Command: "xterm", Args: []string{"-e"}}},
		TerminalApps:     []TerminalApp{{ID: "wez", Name: "WezTerm", Command: "wezterm", ArgsTemplate: []string{"start", "--cwd", "{path}"}}},
		Shells:           []ShellEntry{{ID: "zsh", Name: "zsh", Command: "/bin/zsh", Args: []string{"-l"}}},
		TerminalProfiles: []TerminalProfile{{ID: "wez-zsh", Name: "WezTerm + zsh", TerminalID: "wez", ShellID: "zsh", Args: []string{"{path}"}, Default: true}},
		PeriodicSync:     "15m",
		Remotes: []RemoteEntry{{
			Alias: "my-server", ServerDir: "~/srv", Editor: "code",
			Window:       &WindowState{X: 5, Y: 6, Width: 800, Height: 600},
			PeriodicSync: "5m", ShowPullPlan: "on", SidebarCollapsed: new(false),
		}},
		RemoteTint: "#8b5cf6",
		Local: &SessionPrefs{PeriodicSync: "30m", ShowPullPlan: "auto", SidebarCollapsed: new(true),
			Window: &WindowState{X: 3, Y: 4, Width: 1000, Height: 650}},
		SessionView:   SessionViewPill,
		CloneLayout:   CloneLayoutPage,
		CloneSplit:    0.3,
		HistoryDetail: &HistoryDetail{Place: HistoryDetailFull, Width: 420, Height: 300, Dock: 480},
		OpenSessions:  &OpenSessions{Hosts: []string{"my-server", "other"}, Active: "other"},
	}
}

// The view of the main window's sessions reads as tabs when absent or
// unknown (#391), and a known view reads as itself whatever its case.
func TestSessionViewOf(t *testing.T) {
	for saved, want := range map[string]string{
		"": "tabs", "tabs": "tabs", "pill": "pill", "windows": "tabs",
		" Windows ": "tabs", "PILL": "pill", "compact": "tabs", "window": "tabs",
	} {
		if got := SessionViewOf(saved); got != want {
			t.Errorf("SessionViewOf(%q) = %q, want %q", saved, got, want)
		}
	}
	if SessionViews[0] != SessionViewTabs || len(SessionViews) != 2 {
		t.Errorf("views = %v, want tabs first of two", SessionViews)
	}
}

// The layout of an opened clone reads as split when absent or unknown
// (#547), and a known layout reads as itself whatever its case.
func TestCloneLayoutOf(t *testing.T) {
	for saved, want := range map[string]string{
		"": "split", "split": "split", "page": "page", " Inline ": "inline",
		"PAGE": "page", "full": "split", "tabs": "split",
	} {
		if got := CloneLayoutOf(saved); got != want {
			t.Errorf("CloneLayoutOf(%q) = %q, want %q", saved, got, want)
		}
	}
	if CloneLayouts[0] != CloneLayoutSplit || len(CloneLayouts) != 3 {
		t.Errorf("layouts = %v, want split first of three", CloneLayouts)
	}
}

// The list's share of the split layout reads as 42 % when absent, zero or
// out of range (#570), and a share within the range reads as itself.
func TestCloneSplitOf(t *testing.T) {
	for saved, want := range map[float64]float64{
		0: 0.42, -0.3: 0.42, 0.1: 0.42, 0.149: 0.42, 0.851: 0.42, 0.9: 0.42, 1: 0.42, 1.5: 0.42,
		math.NaN(): 0.42, math.Inf(1): 0.42, math.Inf(-1): 0.42,
		0.15: 0.15, 0.3: 0.3, 0.42: 0.42, 0.6: 0.6, 0.85: 0.85,
	} {
		if got := CloneSplitOf(saved); got != want {
			t.Errorf("CloneSplitOf(%v) = %v, want %v", saved, got, want)
		}
	}
}

// The History's version detail reads its defaults when absent, unknown or
// out of range (#574, #580), and each value within range reads as itself.
func TestHistoryDetailOf(t *testing.T) {
	def := HistoryDetail{Place: "right", Width: 380, Height: 232, Dock: 320}
	for _, c := range []struct {
		saved *HistoryDetail
		want  HistoryDetail
	}{
		{nil, def},
		{&HistoryDetail{}, def},
		{&HistoryDetail{Place: "Below "}, HistoryDetail{Place: "below", Width: 380, Height: 232, Dock: 320}},
		{&HistoryDetail{Place: " FULL"}, HistoryDetail{Place: "full", Width: 380, Height: 232, Dock: 320}},
		{&HistoryDetail{Place: "left", Width: 299, Height: 119, Dock: 199}, def},
		{&HistoryDetail{Width: 4001, Height: 4001, Dock: 4001}, def},
		{&HistoryDetail{Place: "right", Width: 300, Height: 120, Dock: 200}, HistoryDetail{Place: "right", Width: 300, Height: 120, Dock: 200}},
		{&HistoryDetail{Place: "below", Width: 4000, Height: 4000, Dock: 4000}, HistoryDetail{Place: "below", Width: 4000, Height: 4000, Dock: 4000}},
	} {
		if got := HistoryDetailOf(c.saved); got != c.want {
			t.Errorf("HistoryDetailOf(%+v) = %+v, want %+v", c.saved, got, c.want)
		}
	}
}

// global.history_detail is additive (#574): a saved detail loads and
// saves back, a file without it saves without it, and a value of the wrong
// shape out of range still loads.
func TestHistoryDetailInTheFile(t *testing.T) {
	cfg, err := Parse(configJSON(`,"history_detail":{"place":"below","height":300}`))
	if err != nil {
		t.Fatalf("a config with history_detail must load: %v", err)
	}
	if got := ExtractPrefs(cfg).HistoryDetail; got == nil || *got != (HistoryDetail{Place: "below", Height: 300}) {
		t.Errorf("history_detail = %+v", got)
	}
	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"history_detail": {`) || !strings.Contains(string(data), `"height": 300`) || strings.Contains(string(data), `"width"`) {
		t.Errorf("the saved file lost history_detail or gained a default:\n%s", data)
	}
	if cfg, err = Parse(configJSON(``)); err != nil {
		t.Fatal(err)
	}
	if data, err = Marshal(cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"roots"`) || strings.Contains(string(data), "history_detail") {
		t.Errorf("a file without history_detail must save without it:\n%s", data)
	}
	// The full-width place and its height load and save back (#580).
	if cfg, err = Parse(configJSON(`,"history_detail":{"place":"full","dock":480}`)); err != nil {
		t.Fatalf("a full-width detail must load: %v", err)
	}
	if got := HistoryDetailOf(cfg.Global.HistoryDetail); got != (HistoryDetail{Place: "full", Width: 380, Height: 232, Dock: 480}) {
		t.Errorf("a full-width detail reads %+v", got)
	}
	if data, err = Marshal(cfg); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"place": "full"`) || !strings.Contains(string(data), `"dock": 480`) {
		t.Errorf("the saved file lost the full-width detail:\n%s", data)
	}
	if cfg, err = Parse(configJSON(`,"history_detail":{"place":"top","width":9000}`)); err != nil {
		t.Fatalf("a detail out of range must still load: %v", err)
	}
	if got := HistoryDetailOf(cfg.Global.HistoryDetail); got != (HistoryDetail{Place: "right", Width: 380, Height: 232, Dock: 320}) {
		t.Errorf("an out-of-range detail reads %+v", got)
	}
}

// global.clone_split is additive (#570): a saved share loads and saves
// back, a file without it saves without it, and a share out of range
// still loads and reads as the default.
func TestCloneSplitInTheFile(t *testing.T) {
	cfg, err := Parse(configJSON(`,"clone_split":0.3`))
	if err != nil {
		t.Fatalf("a config with clone_split must load: %v", err)
	}
	if cfg.Global.CloneSplit != 0.3 || ExtractPrefs(cfg).CloneSplit != 0.3 {
		t.Errorf("clone_split = %v, want 0.3", cfg.Global.CloneSplit)
	}
	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"clone_split": 0.3`) {
		t.Errorf("the saved file lost clone_split:\n%s", data)
	}

	cfg, err = Parse(configJSON(``))
	if err != nil {
		t.Fatal(err)
	}
	if data, err = Marshal(cfg); err != nil {
		t.Fatal(err)
	}
	// Positive control: the same file does hold the key next to it.
	if !strings.Contains(string(data), `"roots"`) || strings.Contains(string(data), "clone_split") {
		t.Errorf("a file without clone_split must save without it:\n%s", data)
	}

	cfg, err = Parse(configJSON(`,"clone_split":2`))
	if err != nil {
		t.Fatalf("a share out of range must still load: %v", err)
	}
	if got := CloneSplitOf(cfg.Global.CloneSplit); got != DefaultCloneSplit {
		t.Errorf("clone_split 2 reads %v, want the default", got)
	}
}

// The tint of remote windows reads as the default blue when absent or not a
// preset (#331), and a preset reads as itself whatever its case.
func TestRemoteTintOf(t *testing.T) {
	for saved, want := range map[string]string{
		"": "#3b82f6", "#8b5cf6": "#8b5cf6", " #F43F5E ": "#f43f5e", "#123456": "#3b82f6", "red": "#3b82f6",
	} {
		if got := RemoteTintOf(saved); got != want {
			t.Errorf("RemoteTintOf(%q) = %q, want %q", saved, got, want)
		}
	}
	if DefaultRemoteTint != "#3b82f6" || len(RemoteTintPresets) != 6 {
		t.Errorf("presets = %v, default %s", RemoteTintPresets, DefaultRemoteTint)
	}
}

func fullGlobal() GlobalConfig {
	yes := true
	c := &Config{Global: GlobalConfig{
		Roots:                []string{"~/git"},
		NestedScanDepth:      2,
		IgnoredClones:        []string{"/tmp/ignored"},
		Collapsed:            &CollapsedState{Sources: []string{"src"}, Repos: []string{"src/org/repo"}, View: "all"},
		CredentialSSH:        &SSHGlobal{},
		CredentialGCM:        &GCMGlobal{},
		CredentialToken:      &TokenGlobal{},
		AIHarnesses:          []AIHarnessEntry{{Name: "Harness", Command: "harness"}},
		PRBadgesEnabled:      &yes,
		PRIncludeDrafts:      &yes,
		CheckGlobalGitignore: &yes,
	}}
	ApplyPrefs(c, fullPrefs())
	return c.Global
}

func jsonKey(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return name
}

func TestPrefsRoundTrip(t *testing.T) {
	full := fullPrefs()
	fv := reflect.ValueOf(full)
	for i := 0; i < fv.NumField(); i++ {
		name := fv.Type().Field(i).Name
		if fv.Field(i).IsZero() {
			t.Fatalf("fullPrefs leaves %s zero: the round trip would not cover it", name)
		}
		t.Run(name, func(t *testing.T) {
			var p ClientPrefs
			reflect.ValueOf(&p).Elem().Field(i).Set(fv.Field(i))
			c := &Config{}
			ApplyPrefs(c, p)
			if got := ExtractPrefs(c); !reflect.DeepEqual(got, p) {
				t.Errorf("round trip of %s:\n got %+v\nwant %+v", name, got, p)
			}
		})
	}

	c := &Config{}
	ApplyPrefs(c, full)
	got := ExtractPrefs(c)
	if !reflect.DeepEqual(got, full) {
		t.Fatalf("full round trip:\n got %+v\nwant %+v", got, full)
	}
	// The copy is detached in both directions.
	got.Editors[0].Name = "changed"
	got.Remotes[0].Window.X = 99
	*got.Remotes[0].SidebarCollapsed = true
	got.Local.Window.X = 99
	*got.Local.SidebarCollapsed = false
	got.TerminalProfiles[0].Args[0] = "changed"
	if again := ExtractPrefs(c); !reflect.DeepEqual(again, full) {
		t.Errorf("mutating an extracted copy changed the config: %+v", again)
	}
}

func TestApplyPrefsKeepsDomainKeys(t *testing.T) {
	c := &Config{Global: fullGlobal()}
	shared := c.Global.Collapsed
	before := *shared

	ApplyPrefs(c, ClientPrefs{})

	if !reflect.DeepEqual(*shared, before) {
		t.Errorf("ApplyPrefs wrote through a shared collapsed state: %+v", *shared)
	}
	want := fullGlobal().Collapsed
	want.Sidebar = false
	if !reflect.DeepEqual(c.Global.Collapsed, want) {
		t.Errorf("collapsed = %+v, want %+v", c.Global.Collapsed, want)
	}
}

func TestStripClientPrefs(t *testing.T) {
	full := fullGlobal()
	c := &Config{Global: full}
	StripClientPrefs(c)

	fullV, gotV := reflect.ValueOf(full), reflect.ValueOf(c.Global)
	seen := make(map[string]bool)
	for i := 0; i < fullV.NumField(); i++ {
		field := fullV.Type().Field(i)
		if !field.IsExported() {
			continue // Persistence extensions have no client preference classification.
		}
		key := jsonKey(field)
		seen[key] = true
		if fullV.Field(i).IsZero() {
			t.Fatalf("fullGlobal leaves %q zero: the strip would not cover it", key)
		}
		switch globalKeyClass[key] {
		case "client":
			if !gotV.Field(i).IsZero() {
				t.Errorf("client key %q survived the strip: %+v", key, gotV.Field(i).Interface())
			}
		case "domain":
			if !reflect.DeepEqual(gotV.Field(i).Interface(), fullV.Field(i).Interface()) {
				t.Errorf("domain key %q changed: %+v", key, gotV.Field(i).Interface())
			}
		case "split":
			want := *full.Collapsed
			want.Sidebar = false
			if c.Global.Collapsed == nil || !reflect.DeepEqual(*c.Global.Collapsed, want) {
				t.Errorf("collapsed = %+v, want %+v", c.Global.Collapsed, want)
			}
		default:
			t.Errorf("global key %q has no class: add it to globalKeyClass and, if it is a client key, to ClientPrefs", key)
		}
	}
	for key := range globalKeyClass {
		if !seen[key] {
			t.Errorf("globalKeyClass lists %q, which GlobalConfig no longer has", key)
		}
	}

	// A collapsed state that only held the sidebar disappears.
	only := &Config{Global: GlobalConfig{Collapsed: &CollapsedState{Sidebar: true}}}
	StripClientPrefs(only)
	if only.Global.Collapsed != nil {
		t.Errorf("sidebar-only collapsed survived: %+v", only.Global.Collapsed)
	}
}

func TestPreserveClientPrefs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitbox.json")
	host := &Config{Version: CurrentVersion, Global: fullGlobal(), Accounts: map[string]Account{}, Sources: map[string]Source{}}
	host.Global.Collapsed = &CollapsedState{Sidebar: true}
	host.Global.Terminals = nil // the legacy key never survives a load
	if err := Save(host, path); err != nil {
		t.Fatal(err)
	}
	onDisk, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := ExtractPrefs(onDisk)
	if len(want.Remotes) != 1 || want.Theme != "dark" {
		t.Fatalf("fixture lost its client keys on load: %+v", want)
	}

	// The server works on a config without client keys, changes the domain
	// and saves it over the host's file.
	server, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	StripClientPrefs(server)
	server.Global.IgnoredClones = append(server.Global.IgnoredClones, "/tmp/second")
	PreserveClientPrefs(server, onDisk)
	if err := Save(server, path); err != nil {
		t.Fatal(err)
	}

	after, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := ExtractPrefs(after); !reflect.DeepEqual(got, want) {
		t.Errorf("client keys after the server save:\n got %+v\nwant %+v", got, want)
	}
	if got := after.Global.IgnoredClones; len(got) != 2 || got[1] != "/tmp/second" {
		t.Errorf("domain change lost: ignored_clones = %v", got)
	}
}

func configJSON(global string) []byte {
	return []byte(`{"version":5,"global":{"roots":["~/git"]` + global + `},"accounts":{},"sources":{}}`)
}

func TestRemotesValidation(t *testing.T) {
	tests := []struct {
		name    string
		remotes string
		wantErr string
	}{
		{"valid", `[{"alias":"my-server"},{"alias":"box.lan_2","server_dir":"~/srv"},{"alias":"me@abs","server_dir":"/opt/gitbox"},{"alias":"win","server_dir":"C:\\gitbox"}]`, ""},
		{"empty alias", `[{"alias":""}]`, "alias"},
		{"alias with space", `[{"alias":"my server"}]`, "alias"},
		{"alias with two users", `[{"alias":"a@b@host"}]`, "alias"},
		{"alias with an empty user", `[{"alias":"@host"}]`, "alias"},
		{"alias with an empty host", `[{"alias":"me@"}]`, "alias"},
		{"alias whose host is an option", `[{"alias":"me@-oProxyCommand=x"}]`, "alias"},
		{"alias read as an option", `[{"alias":"-oProxyCommand=x"}]`, "alias"},
		{"alias too long", `[{"alias":"` + strings.Repeat("a", 65) + `"}]`, "alias"},
		{"duplicate alias", `[{"alias":"one"},{"alias":"one"}]`, "duplicate alias"},
		{"relative server_dir", `[{"alias":"one","server_dir":"srv/gitbox"}]`, "server_dir"},
		{"bare tilde server_dir", `[{"alias":"one","server_dir":"~other/srv"}]`, "server_dir"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse(configJSON(`,"remotes":` + tt.remotes))
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Parse: %v", err)
				}
				if len(cfg.Global.Remotes) != 4 {
					t.Errorf("remotes = %+v", cfg.Global.Remotes)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Parse error = %v, want one naming %q", err, tt.wantErr)
			}
		})
	}
}

// TestValidRemoteAlias: an alias is an ssh_config alias or a host name,
// optionally after one user and an '@' (#485), and never an ssh option.
func TestValidRemoteAlias(t *testing.T) {
	for _, ok := range []string{"a", "my-server", "box.lan_2", "me@host", "first.last@build-box.lan", "_svc@10.0.0.7",
		strings.Repeat("a", 64), "me@" + strings.Repeat("h", 61)} {
		if !ValidRemoteAlias(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "-oProxyCommand=x", "-me@host", "me@-oProxyCommand=x", "@host", "me@", "@", "a@b@host",
		"me @host", "me@host name", "host:22", "me@host;id", "me@$(id)", "me@host\n", `dom\me@host`,
		strings.Repeat("a", 65), "me@" + strings.Repeat("h", 62)} {
		if ValidRemoteAlias(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

// TestAdditiveKeysKeepVersion6 pins the decision to keep version 6 when
// adding optional keys. V6 loaders, like v5 ones, accept unknown members;
// v6 itself came from removing the mirrors section, not from adding a key.
func TestAdditiveKeysKeepVersion6(t *testing.T) {
	if CurrentVersion != 6 {
		t.Fatalf("CurrentVersion = %d: revisit the unknown-key policy with the bump", CurrentVersion)
	}
	data := []byte(`{"version":6,"future_top_level":{"a":1},"global":{"roots":["~/git"],"future_key":"x","remotes":[{"alias":"one","future_field":true}]},"accounts":{},"sources":{}}`)
	cfg, err := Parse(data)
	if err != nil {
		t.Fatalf("a v6 config with unknown keys must load: %v", err)
	}
	if len(cfg.Global.Roots) != 1 || len(cfg.Global.Remotes) != 1 {
		t.Errorf("known keys lost next to unknown ones: %+v", cfg.Global)
	}
}

func TestWindowFor(t *testing.T) {
	p := fullPrefs()
	p.Local = nil
	ws := &WindowState{X: 42}
	remote := &WindowState{X: 7}

	// A window per session: the local one falls back to global.window
	// until it has its own; a remote keeps its entry's.
	general := cloneWindow(p.Window)
	if got := p.WindowFor("", true); !reflect.DeepEqual(got, general) {
		t.Errorf("WindowFor(\"\", per session) without global.local = %v, want the general %v", got, general)
	}
	if !p.SetWindow("", true, ws) || !reflect.DeepEqual(p.Local.Window, ws) || !reflect.DeepEqual(p.Window, general) {
		t.Errorf("local window per session: local = %+v, general = %v", p.Local, p.Window)
	}
	if !p.SetWindow("my-server", true, remote) || !reflect.DeepEqual(p.Remotes[0].Window, remote) || !reflect.DeepEqual(p.Local.Window, ws) {
		t.Errorf("remote window not stored in its own entry")
	}
	if got := p.WindowFor("", true); !reflect.DeepEqual(got, ws) {
		t.Errorf("WindowFor(\"\", per session) = %v", got)
	}
	if got := p.WindowFor("my-server", true); !reflect.DeepEqual(got, remote) {
		t.Errorf("WindowFor(my-server, per session) = %v", got)
	}

	// Without a window per session, every session uses global.window.
	shared := &WindowState{X: 1}
	if !p.SetWindow("my-server", false, shared) || p.Window != shared || !reflect.DeepEqual(p.Remotes[0].Window, remote) {
		t.Errorf("shared window not stored in global.window")
	}
	for _, alias := range []string{"", "my-server"} {
		if got := p.WindowFor(alias, false); got != shared {
			t.Errorf("WindowFor(%q, shared) = %v", alias, got)
		}
	}

	if p.SetWindow("unknown", true, ws) {
		t.Errorf("SetWindow accepted an alias that names no remote")
	}
	if got := p.WindowFor("unknown", true); got != nil {
		t.Errorf("WindowFor(unknown) = %v", got)
	}
}

// A config without per-session keys resolves every session to the general
// values, exactly as before #385.
func TestSessionPrefsFallBackToTheGeneralValues(t *testing.T) {
	for name, general := range map[string]ClientPrefs{
		"no values": {Remotes: []RemoteEntry{{Alias: "my-server"}}},
		"general values": {PeriodicSync: "15m", ShowPullPlan: new(true), SidebarCollapsed: true,
			Remotes: []RemoteEntry{{Alias: "my-server"}}},
		"invalid session values": {PeriodicSync: "5m", Local: &SessionPrefs{PeriodicSync: "2h", ShowPullPlan: "maybe"},
			Remotes: []RemoteEntry{{Alias: "my-server", PeriodicSync: "never", ShowPullPlan: "yes"}}},
	} {
		t.Run(name, func(t *testing.T) {
			wantSync, wantEff := general.PeriodicSync, general.PeriodicSync
			if wantSync == "" {
				wantSync, wantEff = DefaultPeriodicSync, DefaultPeriodicSync
			}
			for _, alias := range []string{"", "my-server"} {
				if got := general.PeriodicSyncFor(alias); got != wantSync {
					t.Errorf("PeriodicSyncFor(%q) = %q, want %q", alias, got, wantSync)
				}
				if got := general.ShowPullPlanFor(alias); !reflect.DeepEqual(got, general.ShowPullPlan) {
					t.Errorf("ShowPullPlanFor(%q) = %v, want %v", alias, got, general.ShowPullPlan)
				}
				if got := general.SidebarCollapsedFor(alias); got != general.SidebarCollapsed {
					t.Errorf("SidebarCollapsedFor(%q) = %v", alias, got)
				}
				eff := general.ForSession(alias)
				if eff.PeriodicSync != wantEff || !reflect.DeepEqual(eff.ShowPullPlan, general.ShowPullPlan) ||
					eff.SidebarCollapsed != general.SidebarCollapsed {
					t.Errorf("ForSession(%q) = %+v, want the general values", alias, eff)
				}
			}
		})
	}
}

// Setting a value for one session leaves the other sessions and the
// general value alone, and survives a save and a load (#385).
func TestUpdateSessionChangesOnlyThatSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gitbox.json")
	cfg := &Config{Version: CurrentVersion, Global: GlobalConfig{Roots: []string{"~/git"}}, Accounts: map[string]Account{}, Sources: map[string]Source{}}
	ApplyPrefs(cfg, ClientPrefs{PeriodicSync: "15m", SidebarCollapsed: true,
		Remotes: []RemoteEntry{{Alias: "host-a"}, {Alias: "host-b"}}})
	p := ExtractPrefs(cfg)

	if !p.UpdateSession("host-a", func(s *SessionPrefs) { s.PeriodicSync = "off"; s.ShowPullPlan = "on"; s.SidebarCollapsed = new(false) }) {
		t.Fatal("UpdateSession(host-a) refused a configured remote")
	}
	if !p.UpdateSession("", func(s *SessionPrefs) { s.PeriodicSync = "5m"; s.ShowPullPlan = "auto" }) {
		t.Fatal("UpdateSession(local) refused")
	}
	if p.UpdateSession("unknown", func(s *SessionPrefs) { s.PeriodicSync = "5m" }) {
		t.Error("UpdateSession accepted an alias that names no remote")
	}
	ApplyPrefs(cfg, p)
	if err := Save(cfg, path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := ExtractPrefs(loaded)

	check := func(alias, sync string, plan *bool, sidebar bool) {
		t.Helper()
		if v := got.PeriodicSyncFor(alias); v != sync {
			t.Errorf("PeriodicSyncFor(%q) = %q, want %q", alias, v, sync)
		}
		if v := got.ShowPullPlanFor(alias); !reflect.DeepEqual(v, plan) {
			t.Errorf("ShowPullPlanFor(%q) = %v, want %v", alias, v, plan)
		}
		if v := got.SidebarCollapsedFor(alias); v != sidebar {
			t.Errorf("SidebarCollapsedFor(%q) = %v, want %v", alias, v, sidebar)
		}
	}
	check("host-a", "off", new(true), false)
	check("", "5m", nil, true)
	check("host-b", "15m", nil, true) // untouched: the general values
	if got.PeriodicSync != "15m" || got.ShowPullPlan != nil || !got.SidebarCollapsed {
		t.Errorf("general values changed: sync %q, plan %v, sidebar %v", got.PeriodicSync, got.ShowPullPlan, got.SidebarCollapsed)
	}
	if b := got.Remotes[1]; b.PeriodicSync != "" || b.ShowPullPlan != "" || b.SidebarCollapsed != nil {
		t.Errorf("host-b gained session values: %+v", b)
	}

	// A local session left without values of its own drops global.local.
	got.UpdateSession("", func(s *SessionPrefs) { *s = SessionPrefs{} })
	if got.Local != nil {
		t.Errorf("empty global.local kept: %+v", got.Local)
	}
}

// An older build decodes RemoteEntry without the session keys and drops
// them on save; the remote then reads the general values (#356).
func TestDroppedRemoteSessionKeysFallBack(t *testing.T) {
	type olderRemoteEntry struct {
		Alias  string       `json:"alias"`
		Window *WindowState `json:"window,omitempty"`
	}
	var older []olderRemoteEntry
	if err := json.Unmarshal([]byte(`[{"alias":"host-a","periodic_sync":"5m","show_pull_plan":"off","sidebar_collapsed":true}]`), &older); err != nil {
		t.Fatal(err)
	}
	saved, err := json.Marshal(older)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(configJSON(`,"periodic_sync":"30m","remotes":` + string(saved)))
	if err != nil {
		t.Fatal(err)
	}
	p := ExtractPrefs(cfg)
	if got := p.PeriodicSyncFor("host-a"); got != "30m" {
		t.Errorf("PeriodicSyncFor after an older save = %q, want the general 30m", got)
	}
	if p.ShowPullPlanFor("host-a") != nil || p.SidebarCollapsedFor("host-a") {
		t.Errorf("dropped pull plan or sidebar did not fall back: %+v", p.Remotes[0])
	}
}

// schemaProps returns the "properties" object found by following path from
// the root of the JSON schema.
func schemaProps(t *testing.T, path ...string) (props map[string]json.RawMessage, required []string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "json", "gitbox.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	node := json.RawMessage(data)
	for _, step := range path {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(node, &obj); err != nil {
			t.Fatalf("schema at %q: %v", step, err)
		}
		next, ok := obj[step]
		if !ok {
			t.Fatalf("schema has no %q on the way to %v", step, path)
		}
		node = next
	}
	var obj struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(node, &obj); err != nil {
		t.Fatal(err)
	}
	return obj.Properties, obj.Required
}

// TestSchemaKeepsRemoteKeysOptional protects the config contract introduced
// by #236: a file without these keys stays valid.
func TestSchemaKeepsRemoteKeysOptional(t *testing.T) {
	check := func(optional []string, path ...string) {
		t.Helper()
		_, required := schemaProps(t, path...)
		for _, key := range optional {
			if slices.Contains(required, key) {
				t.Errorf("schema %v requires %q; it must stay optional", path, key)
			}
		}
	}
	check([]string{"remotes"}, "properties", "global")
	check([]string{"server_dir", "editor", "window", "periodic_sync", "show_pull_plan", "sidebar_collapsed"},
		"properties", "global", "properties", "remotes", "items")
	check([]string{"local"}, "properties", "global")
	check([]string{"periodic_sync", "show_pull_plan", "sidebar_collapsed", "window"},
		"properties", "global", "properties", "local")

	_, required := schemaProps(t, "properties", "global", "properties", "remotes", "items")
	if len(required) != 1 || required[0] != "alias" {
		t.Errorf("a remote entry must require exactly \"alias\", got %v", required)
	}
}

// TestOlderConfigsWithoutRemoteKeys: a v5 file written by an older gitbox,
// without remotes or with the retired experimental_remote key in either
// state, loads with its remotes as they are, and the next save writes the
// current schema: the remotes stay and experimental_remote is gone (#336).
func TestOlderConfigsWithoutRemoteKeys(t *testing.T) {
	for name, tc := range map[string]struct {
		global  string
		remotes []string
	}{
		"no remote keys":               {global: `"roots": ["~/git"]`},
		"experimental_remote false":    {global: `"roots": ["~/git"], "experimental_remote": false`},
		"experimental_remote true":     {global: `"roots": ["~/git"], "experimental_remote": true`},
		"remotes with the retired key": {global: `"roots": ["~/git"], "experimental_remote": false, "remotes": [{"alias": "host-a"}, {"alias": "host-b"}]`, remotes: []string{"host-a", "host-b"}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := Parse([]byte(`{"version": 5, "global": {` + tc.global + `}, "accounts": {}, "sources": {}}`))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			aliases := func(c *Config) []string {
				var out []string
				for _, r := range ExtractPrefs(c).Remotes {
					out = append(out, r.Alias)
				}
				return out
			}
			if got := aliases(cfg); !slices.Equal(got, tc.remotes) {
				t.Fatalf("remotes = %v, want %v", got, tc.remotes)
			}
			path := filepath.Join(t.TempDir(), "gitbox.json")
			if err := Save(cfg, path); err != nil {
				t.Fatalf("Save: %v", err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "experimental_remote") {
				t.Errorf("the saved file still has experimental_remote:\n%s", data)
			}
			again, err := Load(path)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := aliases(again); !slices.Equal(got, tc.remotes) {
				t.Errorf("remotes after save = %v, want %v", got, tc.remotes)
			}
		})
	}
}
