package config

import (
	"slices"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/freshness"
)

// TestFreshnessFor resolves every session through the one resolver (#436):
// an unset interval gives the default quick check with its tiers, an
// explicit off gives none, and an explicit value keeps its interval.
func TestFreshnessFor(t *testing.T) {
	five, _ := time.ParseDuration(DefaultPeriodicSync)
	defaults := freshness.Settings{MaxAge: freshness.DefaultMaxAge, IdleSweep: true, IdleAge: freshness.DefaultIdleAge}
	cases := []struct {
		name     string
		prefs    ClientPrefs
		alias    string
		interval time.Duration
		settings freshness.Settings
	}{
		{"unset", ClientPrefs{}, "", five, defaults},
		{"explicit off", ClientPrefs{Local: &SessionPrefs{PeriodicSync: "off", MaxFetchAge: "1h"}}, "", 0, freshness.Settings{}},
		{"general off", ClientPrefs{PeriodicSync: "off"}, "", 0, freshness.Settings{}},
		{"an existing periodic_sync keeps its interval", ClientPrefs{PeriodicSync: "30m"}, "", 30 * time.Minute, defaults},
		{"one minute", ClientPrefs{Local: &SessionPrefs{PeriodicSync: "1m"}}, "", time.Minute, defaults},
		{"session values", ClientPrefs{Remotes: []RemoteEntry{{Alias: "box", PeriodicSync: "15m", MaxFetchAge: "6h", IdleSweep: "off"}}}, "box",
			15 * time.Minute, freshness.Settings{MaxAge: 6 * time.Hour, IdleAge: time.Hour}},
		{"a one-hour maximum halves the idle age", ClientPrefs{Local: &SessionPrefs{MaxFetchAge: "1h"}}, "", five,
			freshness.Settings{MaxAge: time.Hour, IdleSweep: true, IdleAge: 30 * time.Minute}},
		{"invalid values read as unset", ClientPrefs{Local: &SessionPrefs{PeriodicSync: "2m", MaxFetchAge: "2d", IdleSweep: "maybe"}}, "", five, defaults},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.prefs.FreshnessFor(tc.alias)
			if f.Interval != tc.interval || f.Settings != tc.settings {
				t.Errorf("FreshnessFor = %v %+v, want %v %+v", f.Interval, f.Settings, tc.interval, tc.settings)
			}
			if f.Off() != (tc.interval == 0) {
				t.Errorf("Off() = %v", f.Off())
			}
			if f.Settings.MaxAge > 0 && f.Settings.IdleAge >= f.Settings.MaxAge {
				t.Errorf("idle age %v is not shorter than the maximum age %v", f.Settings.IdleAge, f.Settings.MaxAge)
			}
		})
	}
}

// TestFreshnessPrefsResolveRefusesInvalid: Resolve is what a window's
// setters and a host's SetFreshness check with; it refuses anything
// Settings does not offer.
func TestFreshnessPrefsResolveRefusesInvalid(t *testing.T) {
	valid := FreshnessPrefs{PeriodicSync: "1m", MaxFetchAge: "12h", IdleSweep: "on"}
	if _, err := valid.Resolve(); err != nil {
		t.Fatalf("positive control: %v", err)
	}
	for _, bad := range []FreshnessPrefs{
		{PeriodicSync: "15s", MaxFetchAge: "12h", IdleSweep: "on"},
		{PeriodicSync: "", MaxFetchAge: "12h", IdleSweep: "on"},
		{PeriodicSync: "5m", MaxFetchAge: "48h", IdleSweep: "on"},
		{PeriodicSync: "5m", MaxFetchAge: "", IdleSweep: "on"},
		{PeriodicSync: "5m", MaxFetchAge: "12h", IdleSweep: "true"},
	} {
		if _, err := bad.Resolve(); err == nil {
			t.Errorf("Resolve(%+v) accepted", bad)
		}
	}
}

// Every idle age the choices produce is shorter than its maximum age, and
// the default maximum age is a choice.
func TestFreshnessChoices(t *testing.T) {
	if !slices.Contains(MaxFetchAgeChoices, DefaultMaxFetchAge) || DefaultMaxFetchAge != "24h" {
		t.Errorf("DefaultMaxFetchAge = %q", DefaultMaxFetchAge)
	}
	if !ValidPeriodicSync(DefaultPeriodicSync) || !ValidPeriodicSync("1m") || ValidPeriodicSync("") {
		t.Error("ValidPeriodicSync")
	}
	for _, c := range MaxFetchAgeChoices {
		f, err := FreshnessPrefs{PeriodicSync: "5m", MaxFetchAge: c, IdleSweep: "on"}.Resolve()
		if err != nil || f.Settings.IdleAge <= 0 || f.Settings.IdleAge >= f.Settings.MaxAge {
			t.Errorf("%s: idle age %v, max age %v, %v", c, f.Settings.IdleAge, f.Settings.MaxAge, err)
		}
	}
}

// The new keys round-trip through a save and a load, on the local session
// and on a remote entry.
func TestFreshnessKeysPersist(t *testing.T) {
	path := t.TempDir() + "/gitbox.json"
	cfg := &Config{Version: CurrentVersion, Global: GlobalConfig{Roots: []string{"~/git"}}, Accounts: map[string]Account{}, Sources: map[string]Source{}}
	ApplyPrefs(cfg, ClientPrefs{Remotes: []RemoteEntry{{Alias: "box"}}})
	p := ExtractPrefs(cfg)
	p.UpdateSession("", func(s *SessionPrefs) { s.MaxFetchAge, s.IdleSweep = "6h", "off" })
	p.UpdateSession("box", func(s *SessionPrefs) { s.PeriodicSync, s.MaxFetchAge = "1m", "1h" })
	ApplyPrefs(cfg, p)
	if err := Save(cfg, path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := ExtractPrefs(loaded)
	if c := got.FreshnessChoicesFor(""); c != (FreshnessPrefs{PeriodicSync: DefaultPeriodicSync, MaxFetchAge: "6h", IdleSweep: "off"}) {
		t.Errorf("local choices = %+v", c)
	}
	if c := got.FreshnessChoicesFor("box"); c != (FreshnessPrefs{PeriodicSync: "1m", MaxFetchAge: "1h", IdleSweep: DefaultIdleSweep}) {
		t.Errorf("remote choices = %+v", c)
	}
}
