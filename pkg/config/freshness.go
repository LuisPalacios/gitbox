package config

import (
	"fmt"
	"slices"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/freshness"
)

// The freshness settings of a session (#436): the quick check interval
// (periodic_sync), the maximum full-fetch age (max_fetch_age) and the idle
// sweep (idle_sweep). They are client preferences, kept per session in
// SessionPrefs and RemoteEntry. FreshnessChoicesFor resolves the choices
// and FreshnessFor turns them into the values the fetch planner uses;
// nothing else parses or validates them.

// PeriodicSyncChoices are the quick check intervals Settings offers.
var PeriodicSyncChoices = []string{"off", "1m", "5m", "15m", "30m"}

// DefaultPeriodicSync is the quick check interval of a session that has no
// value of its own and no general periodic_sync.
const DefaultPeriodicSync = "5m"

// MaxFetchAgeChoices are the maximum full-fetch ages Settings offers.
var MaxFetchAgeChoices = []string{"1h", "6h", "12h", "24h"}

// IdleSweepChoices are the values of idle_sweep.
var IdleSweepChoices = []string{"on", "off"}

// DefaultIdleSweep is idle_sweep when unset: the sweep runs.
const DefaultIdleSweep = "on"

// DefaultMaxFetchAge is the choice of freshness.DefaultMaxAge, the one
// default of the maximum age.
var DefaultMaxFetchAge = func() string {
	for _, c := range MaxFetchAgeChoices {
		if d, err := time.ParseDuration(c); err == nil && d == freshness.DefaultMaxAge {
			return c
		}
	}
	panic("config: freshness.DefaultMaxAge is not one of MaxFetchAgeChoices")
}()

// FreshnessPrefs are a session's freshness choices, every one set. They are
// what a window sends a remote host (SetFreshness) and what a host's daemon
// keeps across a restart.
type FreshnessPrefs struct {
	PeriodicSync string `json:"periodicSync"`
	MaxFetchAge  string `json:"maxFetchAge"`
	IdleSweep    string `json:"idleSweep"`
}

// Freshness is what a session's choices resolve to.
type Freshness struct {
	// Choices are the choices it was resolved from.
	Choices FreshnessPrefs
	// Interval is the quick check interval; zero is Off.
	Interval time.Duration
	// Settings are the tiers the fetch planner applies. Off leaves them
	// zero: no maximum age and no idle sweep.
	Settings freshness.Settings
}

// Off reports whether the quick check is Off: then no automatic network
// check of any tier runs.
func (f Freshness) Off() bool { return f.Interval == 0 }

// Resolve checks every choice and returns what they stand for. It refuses
// any value Settings does not offer.
func (f FreshnessPrefs) Resolve() (Freshness, error) {
	switch {
	case !ValidPeriodicSync(f.PeriodicSync):
		return Freshness{}, fmt.Errorf("invalid quick check interval: %q", f.PeriodicSync)
	case !slices.Contains(MaxFetchAgeChoices, f.MaxFetchAge):
		return Freshness{}, fmt.Errorf("invalid maximum fetch age: %q", f.MaxFetchAge)
	case !slices.Contains(IdleSweepChoices, f.IdleSweep):
		return Freshness{}, fmt.Errorf("invalid idle sweep choice: %q", f.IdleSweep)
	}
	out := Freshness{Choices: f}
	if f.PeriodicSync == "off" {
		return out, nil
	}
	interval, err := time.ParseDuration(f.PeriodicSync)
	if err != nil {
		return Freshness{}, err
	}
	maxAge, err := time.ParseDuration(f.MaxFetchAge)
	if err != nil {
		return Freshness{}, err
	}
	out.Interval = interval
	out.Settings = freshness.Settings{MaxAge: maxAge, IdleSweep: f.IdleSweep == "on", IdleAge: freshness.IdleAgeFor(maxAge)}
	return out, nil
}

// FreshnessChoicesFor is the freshness choices of a session: each its own
// when valid, the interval otherwise the general one (PeriodicSyncFor), and
// the defaults for the rest.
func (p *ClientPrefs) FreshnessChoicesFor(alias string) FreshnessPrefs {
	s, _ := p.Session(alias)
	out := FreshnessPrefs{PeriodicSync: p.PeriodicSyncFor(alias), MaxFetchAge: DefaultMaxFetchAge, IdleSweep: DefaultIdleSweep}
	if slices.Contains(MaxFetchAgeChoices, s.MaxFetchAge) {
		out.MaxFetchAge = s.MaxFetchAge
	}
	if slices.Contains(IdleSweepChoices, s.IdleSweep) {
		out.IdleSweep = s.IdleSweep
	}
	return out
}

// FreshnessFor is the one resolver of a session's freshness: its interval
// and the planner's settings. Off yields no tier.
func (p *ClientPrefs) FreshnessFor(alias string) Freshness {
	f, err := p.FreshnessChoicesFor(alias).Resolve()
	if err != nil {
		panic(err) // FreshnessChoicesFor returns valid choices only
	}
	return f
}
