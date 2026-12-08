package harness

import (
	"strings"
	"testing"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// The embedded catalog lists ChatGPT and Claude Desktop with the keys the
// #609 research recorded, and none of its desktop rows is a terminal tool.
func TestKnownDesktopAppsEmbedded(t *testing.T) {
	apps := KnownDesktopApps()
	byName := map[string]DesktopApp{}
	for _, a := range apps {
		byName[a.Name] = a
	}
	chat, ok := byName["ChatGPT"]
	if !ok || chat.WindowsFamily != "OpenAI.Codex_2p2nqsd0c76g0" || chat.WindowsAppID != "App" || chat.MacBundleID != "com.openai.codex" ||
		chat.MacBundle != "ChatGPT.app" || chat.LinuxDesktopID != "" ||
		chat.FolderURL != "codex://threads/new?path={folder}" || chat.Launch[osWindows] != LaunchFolder || chat.Launch[osDarwin] != LaunchFolder {
		t.Errorf("ChatGPT row = %+v", chat)
	}
	claude, ok := byName["Claude Desktop"]
	if !ok || claude.WindowsFamily != "Claude_pzs8sxrjxfjjc" || claude.WindowsAppID != "Claude" ||
		claude.MacBundleID != "com.anthropic.claudefordesktop" || claude.MacBundle != "Claude.app" ||
		claude.LinuxDesktopID != "claude-desktop.desktop" || claude.FolderURL != "claude://code/new?folder={folder}" ||
		claude.Launch[osWindows] != LaunchFolder || claude.Launch[osDarwin] != LaunchFolder || claude.Launch[osLinux] != LaunchOpen {
		t.Errorf("Claude Desktop row = %+v", claude)
	}
	for _, a := range apps {
		for _, tool := range KnownTools() {
			if tool.Name == a.Name {
				t.Errorf("desktop app %q is also a command-line tool", a.Name)
			}
		}
	}
}

const desktopHeader = "| App Name | Company | Category | Windows app | macOS bundle | Linux desktop entry | Folder link | Launch mode | URL |\n" +
	"| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |\n"

func TestParseDesktopAppsValidatesCells(t *testing.T) {
	md := desktopHeader +
		"| **Good** | x | Agentic Desktop | `Acme.Good_abcdefghjk123!App` | `com.acme.good` `Good App.app` | `good.desktop` | `good://open?dir={folder}` | `windows=folder` `macos=open` `linux=none` | u |\n" +
		"| **BadCells** | x | Agentic Desktop | `not an aumid` | `rm -rf.app;` `com.acme.bad` `Bad.app` | `bad.desktop` `x.desktop` | `good://{folder}{folder}` | `windows=run` `macos=open` | u |\n" +
		"| **NoKeys** | x | Agentic Desktop | _N/A_ | `com.acme.nokeys` | _N/A_ | _N/A_ | `macos=open` | u |\n" +
		"| **Cli** | x | Agentic CLI | `X.Y_abcdefghjk123!App` | `X.app` | `x.desktop` | _N/A_ | `macos=open` | u |\n"
	apps := parseDesktopApps(md)
	if len(apps) != 2 {
		t.Fatalf("want Good and BadCells, got %+v", apps)
	}
	good := apps[0]
	if good.Name != "Good" || good.WindowsFamily != "Acme.Good_abcdefghjk123" || good.WindowsAppID != "App" ||
		good.MacBundleID != "com.acme.good" || good.MacBundle != "Good App.app" || good.LinuxDesktopID != "good.desktop" ||
		good.FolderURL != "good://open?dir={folder}" ||
		good.Launch[osWindows] != LaunchFolder || good.Launch[osDarwin] != LaunchOpen || good.Launch[osLinux] != LaunchNone {
		t.Errorf("Good = %+v", good)
	}
	bad := apps[1]
	// Malformed tokens are dropped; two Linux ids are ambiguous, so neither
	// is taken. NoKeys is skipped: it has no detection key on any OS.
	if bad.WindowsFamily != "" || bad.MacBundle != "Bad.app" || bad.MacBundleID != "com.acme.bad" ||
		bad.LinuxDesktopID != "" || bad.FolderURL != "" || len(bad.Launch) != 1 {
		t.Errorf("BadCells kept a malformed token: %+v", bad)
	}
	if len(bad.Launch) == 1 && bad.Launch[osDarwin] != LaunchOpen {
		t.Errorf("BadCells launch = %v", bad.Launch)
	}
	// Desktop rows never become command-line tools.
	if tools := parseDirectory(md); len(tools) != 1 || tools[0].Name != "Cli" {
		t.Errorf("parseDirectory = %+v", tools)
	}
}

// fakeEnv builds a probe environment from a set of existing paths.
func fakeEnv(home string, env map[string]string, paths []string, packages []string) desktopEnv {
	have := map[string]bool{}
	for _, p := range paths {
		have[p] = true
	}
	return desktopEnv{
		home:     home,
		getenv:   func(k string) string { return env[k] },
		exists:   func(p string) bool { return have[p] },
		packages: func() []string { return packages },
	}
}

// Every embedded app is detected as installed or missing on each OS, with
// a fake host, whatever OS runs the test.
func TestDesktopProbePerOS(t *testing.T) {
	apps := KnownDesktopApps()
	if len(apps) == 0 {
		t.Fatal("the catalog has no desktop apps")
	}
	for _, app := range apps {
		t.Run(app.Name, func(t *testing.T) {
			if app.WindowsFamily != "" {
				name := app.WindowsFamily[:strings.LastIndexByte(app.WindowsFamily, '_')]
				pub := app.WindowsFamily[strings.LastIndexByte(app.WindowsFamily, '_')+1:]
				installed := []string{"Other.App_1.0.0.0_x64__abcdefghjk123", name + "_26.1.2.0_x64__" + pub}
				if got := newDesktopProbeFor(osWindows, fakeEnv("", nil, nil, installed))(app); got != app.WindowsFamily {
					t.Errorf("windows installed: got %q", got)
				}
				lookalike := []string{name + "PrimaryRuntime_1.0.0.0_x64__" + pub, name + "_1.0.0.0_x64__zzzzzzzzzzzzz"}
				if got := newDesktopProbeFor(osWindows, fakeEnv("", nil, nil, lookalike))(app); got != "" {
					t.Errorf("windows missing: got %q", got)
				}
			}
			if app.MacBundle != "" {
				for _, where := range []string{"/Applications/" + app.MacBundle, "/Users/me/Applications/" + app.MacBundle} {
					if got := newDesktopProbeFor(osDarwin, fakeEnv("/Users/me", nil, []string{where}, nil))(app); got != where {
						t.Errorf("darwin at %s: got %q", where, got)
					}
				}
				if got := newDesktopProbeFor(osDarwin, fakeEnv("/Users/me", nil, []string{"/Applications/Other.app"}, nil))(app); got != "" {
					t.Errorf("darwin missing: got %q", got)
				}
			}
			if app.LinuxDesktopID != "" {
				for _, dir := range []string{
					"/home/me/.local/share/applications", "/usr/share/applications", "/usr/local/share/applications",
					"/home/me/.local/share/flatpak/exports/share/applications",
					"/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications",
				} {
					where := dir + "/" + app.LinuxDesktopID
					if got := newDesktopProbeFor(osLinux, fakeEnv("/home/me", nil, []string{where}, nil))(app); got != where {
						t.Errorf("linux at %s: got %q", dir, got)
					}
				}
				if got := newDesktopProbeFor(osLinux, fakeEnv("/home/me", nil, nil, nil))(app); got != "" {
					t.Errorf("linux missing: got %q", got)
				}
			}
			// An OS the probe does not know finds nothing.
			if got := newDesktopProbeFor("plan9", fakeEnv("/", nil, []string{"/Applications/" + app.MacBundle}, nil))(app); got != "" {
				t.Errorf("unknown OS: got %q", got)
			}
		})
	}
}

func TestLinuxApplicationDirsHonourXDG(t *testing.T) {
	env := map[string]string{"XDG_DATA_HOME": "/data/home", "XDG_DATA_DIRS": "/opt/share:relative:/srv/share"}
	got := linuxApplicationDirs("/home/me", func(k string) string { return env[k] })
	want := []string{
		"/data/home/applications", "/opt/share/applications", "/srv/share/applications",
		"/home/me/.local/share/flatpak/exports/share/applications",
		"/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("dirs = %v\nwant %v", got, want)
	}
}

// The Windows package list is read once per probe, not once per app.
func TestWindowsProbeReadsPackagesOnce(t *testing.T) {
	calls := 0
	env := desktopEnv{packages: func() []string { calls++; return nil }}
	probe := newDesktopProbeFor(osWindows, env)
	for _, app := range KnownDesktopApps() {
		probe(app)
	}
	probe(KnownDesktopApps()[0])
	if calls != 1 {
		t.Errorf("package list read %d times, want 1", calls)
	}
}

// probeSet is a fake DesktopProbe: name → location.
func probeSet(m map[string]string) DesktopProbe {
	return func(app DesktopApp) string { return m[app.Name] }
}

// A new desktop row in a synthetic catalog is detected with no Go change.
func TestSyncDetectsSyntheticDesktopRow(t *testing.T) {
	md := desktopHeader +
		"| **Brand New** | x | Agentic Desktop | `Brand.New_abcdefghjk123!App` | `com.brand.new` `Brand New.app` | `brand-new.desktop` | _N/A_ | `windows=open` | u |\n"
	apps := parseDesktopApps(md)
	for _, tc := range []struct {
		goos string
		env  desktopEnv
		want string
	}{
		{osWindows, fakeEnv("", nil, nil, []string{"Brand.New_1.2.3.0_x64__abcdefghjk123"}), "Brand.New_abcdefghjk123"},
		{osDarwin, fakeEnv("/Users/me", nil, []string{"/Users/me/Applications/Brand New.app"}, nil), "/Users/me/Applications/Brand New.app"},
		{osLinux, fakeEnv("/home/me", nil, []string{"/usr/share/applications/brand-new.desktop"}, nil), "/usr/share/applications/brand-new.desktop"},
	} {
		out, changed := syncCatalog(nil, nil, nil, apps, (&fakeLookup{}).fn, newDesktopProbeFor(tc.goos, tc.env))
		if !changed || len(out) != 1 {
			t.Fatalf("%s: got %+v, %v", tc.goos, out, changed)
		}
		want := config.AIHarnessEntry{Name: "Brand New", Command: tc.want, Source: SourceDetected, Kind: config.AIHarnessKindDesktop}
		if !Equal(out, []config.AIHarnessEntry{want}) {
			t.Errorf("%s: got %+v, want %+v", tc.goos, out[0], want)
		}
	}
}

func TestSyncDesktopRules(t *testing.T) {
	apps := KnownDesktopApps()
	if len(apps) < 2 {
		t.Skip("need two desktop rows")
	}
	first, second := apps[0], apps[1]
	tool, _ := twoKnown(t)
	lk := &fakeLookup{have: map[string]string{tool.Command: "/bin/" + tool.Command, "/opt/custom": "/opt/custom"}}

	// Fresh detection: command-line tools first, then desktop apps in
	// table order, then user entries.
	in := []config.AIHarnessEntry{{Name: "Custom", Command: "/opt/custom", Source: SourceUser}}
	out, changed := Sync(in, lk.fn, probeSet(map[string]string{second.Name: "where-2", first.Name: "where-1"}))
	if !changed {
		t.Fatal("fresh detection must report a change")
	}
	names := []string{}
	for _, h := range out {
		names = append(names, h.Name)
	}
	if strings.Join(names, ",") != tool.Name+","+first.Name+","+second.Name+",Custom" {
		t.Fatalf("order = %v", names)
	}
	if out[1].Kind != config.AIHarnessKindDesktop || out[1].Command != "where-1" || out[1].Source != SourceDetected {
		t.Errorf("desktop entry = %+v", out[1])
	}
	if out[0].Kind != "" || out[3].Kind != "" {
		t.Errorf("command-line entries gained a kind: %+v", out)
	}

	// The user's flags and args survive; a gone app is flagged, not deleted.
	out[1].Default, out[2].Hidden, out[1].Args = true, true, []string{"--x"}
	out, changed = Sync(out, lk.fn, probeSet(map[string]string{second.Name: "where-2"}))
	if !changed || len(out) != 4 || !out[1].Missing || out[1].Command != "where-1" || !out[1].Default ||
		len(out[1].Args) != 1 || !out[2].Hidden || out[2].Missing {
		t.Fatalf("after uninstall: %+v", out)
	}
	// A reinstall in a new place clears missing and moves the command.
	out, _ = Sync(out, lk.fn, probeSet(map[string]string{first.Name: "moved-1", second.Name: "where-2"}))
	if out[1].Missing || out[1].Command != "moved-1" || !out[1].Default {
		t.Errorf("after reinstall: %+v", out[1])
	}
	// A stable host changes nothing.
	if again, changed := Sync(out, lk.fn, probeSet(map[string]string{first.Name: "moved-1", second.Name: "where-2"})); changed {
		t.Errorf("stable pass changed the list: %+v", again)
	}
	// A nil probe leaves desktop entries alone and adds none.
	if again, changed := Sync(out, lk.fn, nil); changed || !Equal(again, out) {
		t.Errorf("nil probe changed the list: %+v", again)
	}
	if fresh, _ := Sync(nil, lk.fn, nil); len(fresh) != 1 {
		t.Errorf("nil probe detected desktop apps: %+v", fresh)
	}
}

func TestSyncDesktopNameHeldByUserEntry(t *testing.T) {
	app := KnownDesktopApps()[0]
	lk := &fakeLookup{have: map[string]string{"/opt/mine": "/opt/mine"}}
	// A hand-written entry without kind holds the name: it stays a user
	// entry and no desktop duplicate appears.
	in := []config.AIHarnessEntry{{Name: app.Name, Command: "/opt/mine", Source: SourceUser}}
	out, changed := Sync(in, lk.fn, probeSet(map[string]string{app.Name: "somewhere"}))
	if changed || len(out) != 1 || out[0].Kind != "" || out[0].Command != "/opt/mine" {
		t.Errorf("user entry with a desktop name: %+v, changed=%v", out, changed)
	}
	// A user desktop entry outside the catalog is kept as is.
	odd := []config.AIHarnessEntry{{Name: "Elsewhere", Command: "x", Source: SourceUser, Kind: config.AIHarnessKindDesktop, Missing: true}}
	if out, changed := Sync(odd, lk.fn, probeSet(nil)); changed || !Equal(out, odd) {
		t.Errorf("unknown desktop entry changed: %+v", out)
	}
	// A desktop user entry of the catalog keeps its command; only missing moves.
	mine := []config.AIHarnessEntry{{Name: app.Name, Command: "mine", Source: SourceUser, Kind: config.AIHarnessKindDesktop}}
	out, _ = Sync(mine, lk.fn, probeSet(map[string]string{app.Name: "theirs"}))
	if out[0].Command != "mine" || out[0].Missing {
		t.Errorf("user desktop entry: %+v", out[0])
	}
}

// A detected desktop entry whose kind an older Gitbox dropped on save
// (#627) is reclaimed: it gets its kind back, is probed as the app and
// loses the missing flag the command-line lookup gave it. The user's
// default stays.
func TestSyncReclaimsDesktopEntryThatLostItsKind(t *testing.T) {
	app := KnownDesktopApps()[0]
	lk := &fakeLookup{have: map[string]string{}}
	in := []config.AIHarnessEntry{{Name: app.Name, Command: "family_id", Source: SourceDetected, Missing: true, Default: true}}
	out, changed := Sync(in, lk.fn, probeSet(map[string]string{app.Name: "family_id"}))
	want := config.AIHarnessEntry{Name: app.Name, Command: "family_id", Source: SourceDetected, Default: true, Kind: config.AIHarnessKindDesktop}
	if !changed || len(out) != 1 || !Equal(out, []config.AIHarnessEntry{want}) {
		t.Fatalf("reclaim: %+v, changed=%v", out, changed)
	}
	for _, p := range lk.probes {
		if strings.HasPrefix(p, "family_id|") {
			t.Errorf("the reclaimed app went through the command-line lookup: %s", p)
		}
	}
	if again, changed := Sync(out, lk.fn, probeSet(map[string]string{app.Name: "family_id"})); changed {
		t.Errorf("second pass changed: %+v", again)
	}
	// Not installed either: it is still reclaimed, and flagged missing.
	gone, _ := Sync(in, lk.fn, probeSet(nil))
	if len(gone) != 1 || gone[0].Kind != config.AIHarnessKindDesktop || !gone[0].Missing {
		t.Errorf("reclaimed but not installed: %+v", gone)
	}
}

func TestEqualComparesKind(t *testing.T) {
	a := []config.AIHarnessEntry{{Name: "A", Command: "a"}}
	b := []config.AIHarnessEntry{{Name: "A", Command: "a", Kind: config.AIHarnessKindDesktop}}
	if Equal(a, b) {
		t.Error("Equal ignored Kind")
	}
}

// A config written before desktop apps existed loads, syncs with nothing
// new installed and saves byte for byte.
func TestOldConfigSyncsUnchanged(t *testing.T) {
	tool, _ := twoKnown(t)
	src := `{
    "version": 6,
    "global": {"roots": ["~/git"], "ai_harnesses": [
        {"name": "` + tool.Name + `", "command": "/bin/` + tool.Command + `", "source": "detected", "default": true},
        {"name": "Mine", "command": "/opt/mine", "args": ["--a"], "source": "user"}
    ]},
    "accounts": {},
    "sources": {}
}`
	cfg, err := config.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	before, err := config.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	lk := &fakeLookup{have: map[string]string{"/bin/" + tool.Command: "/bin/" + tool.Command, "/opt/mine": "/opt/mine"}}
	out, changed := Sync(cfg.Global.AIHarnesses, lk.fn, probeSet(nil))
	if changed {
		t.Fatalf("sync changed an old config: %+v", out)
	}
	cfg.Global.AIHarnesses = out
	after, err := config.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || strings.Contains(string(after), `"kind"`) {
		t.Errorf("save changed the file:\n%s\n---\n%s", before, after)
	}
}

// RemoteCommand rejects every key a desktop row carries.
func TestRemoteCommandRejectsDesktopApps(t *testing.T) {
	for _, app := range KnownDesktopApps() {
		cands := []string{app.Name, app.WindowsFamily, app.WindowsAppID, app.WindowsFamily + "!" + app.WindowsAppID, app.MacBundleID,
			app.MacBundle, "/Applications/" + app.MacBundle, app.LinuxDesktopID,
			"/usr/share/applications/" + app.LinuxDesktopID, strings.TrimSuffix(app.LinuxDesktopID, ".desktop")}
		for _, c := range cands {
			if c == "" || c == "/Applications/" || c == "/usr/share/applications/" {
				continue
			}
			if got, ok := RemoteCommand(c, nil); ok {
				t.Errorf("RemoteCommand(%q) accepted a desktop app key: %q", c, got)
			}
		}
	}
	if len(KnownDesktopApps()) == 0 {
		t.Error("no desktop apps to check")
	}
}
