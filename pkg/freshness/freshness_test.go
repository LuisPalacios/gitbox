package freshness

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

const (
	c1 = "1111111111111111111111111111111111111111"
	c2 = "2222222222222222222222222222222222222222"
)

// synced is a clone on branch feature, tracking origin/feature, fetched an
// hour ago, whose refs match remote.
func synced() (Clone, Heads) {
	return Clone{
		ID: "src/repo", Account: "acct", Repo: "o/repo", Path: "/clone",
		Local: Local{OK: true, Branch: "feature", UpstreamRemote: "origin", UpstreamBranch: "feature",
			Origin: map[string]string{"main": c1, "feature": c2}},
		LastFetch: now.Add(-time.Hour),
	}, Heads{Default: "main", Branches: map[string]string{"main": c1, "feature": c2}}
}

// fakeSources answers from a fixed table and records its calls.
type fakeSources struct {
	heads   map[string]Heads
	batches map[string]int
	queries int
}

func (f *fakeSources) answer(qs []Query) []Heads {
	out := make([]Heads, len(qs))
	for i, q := range qs {
		h, ok := f.heads[q.ID]
		if !ok {
			h.Failure = Failed
		}
		out[i] = h
	}
	return out
}

func (f *fakeSources) Batch(_ context.Context, account string, qs []Query) []Heads {
	f.batches[account]++
	return f.answer(qs)
}

func (f *fakeSources) Query(_ context.Context, qs []Query) []Heads {
	f.queries += len(qs)
	return f.answer(qs)
}

func TestDecisions(t *testing.T) {
	type tc struct {
		name   string
		mode   Mode
		edit   func(*Clone, *Heads)
		want   Reason
		probes bool // the clone needed a remote query
	}
	cases := []tc{
		{"unchanged batch", ModeBatch, nil, Unchanged, true},
		{"unchanged query", ModeQuery, nil, Unchanged, true},
		{"default branch moved", ModeBatch, func(_ *Clone, h *Heads) { h.Branches["main"] = c2 }, Changed, true},
		{"upstream moved", ModeQuery, func(_ *Clone, h *Heads) { h.Branches["feature"] = c1 }, Changed, true},
		{"upstream gone on origin", ModeBatch, func(_ *Clone, h *Heads) { delete(h.Branches, "feature") }, BranchMissing, true},
		{"origin emptied", ModeBatch, func(_ *Clone, h *Heads) { *h = Heads{} }, BranchMissing, true},
		{"gone on both sides", ModeBatch, func(c *Clone, h *Heads) {
			delete(h.Branches, "feature")
			delete(c.Local.Origin, "feature")
		}, Unchanged, true},
		{"missing local ref", ModeBatch, func(c *Clone, _ *Heads) { delete(c.Local.Origin, "main") }, MissingLocalRef, true},
		{"default renamed upstream", ModeBatch, func(_ *Clone, h *Heads) {
			h.Default = "trunk"
			h.Branches["trunk"] = c1
		}, MissingLocalRef, true},
		{"unreadable refs", ModeBatch, func(c *Clone, _ *Heads) { c.Local = Local{} }, MissingLocalRef, false},
		{"no upstream watches the default only", ModeBatch, func(c *Clone, h *Heads) {
			c.Local.UpstreamRemote, c.Local.UpstreamBranch = "", ""
			delete(h.Branches, "feature")
		}, Unchanged, true},
		{"empty repository on both sides", ModeQuery, func(c *Clone, h *Heads) {
			c.Local = Local{OK: true, Branch: "main", Origin: map[string]string{}}
			*h = Heads{}
		}, Unchanged, true},
		{"heads without a default branch", ModeQuery, func(_ *Clone, h *Heads) { h.Default = "" }, QueryFailed, true},

		// The fallbacks of #428 AC5, plus detached HEAD.
		{"no token", ModeFetch, nil, NoToken, false},
		{"account unknown", Mode(255), func(c *Clone, _ *Heads) { c.Account = "other" }, NoToken, false},
		{"provider error", ModeBatch, func(_ *Clone, h *Heads) { h.Failure = Failed }, ProviderFailed, true},
		{"provider timeout", ModeBatch, func(_ *Clone, h *Heads) { h.Failure = TimedOut }, Timeout, true},
		{"rate limit", ModeBatch, func(_ *Clone, h *Heads) { h.Failure = Limited }, RateLimited, true},
		{"repository not visible", ModeBatch, func(_ *Clone, h *Heads) { h.Failure = Invisible }, NotVisible, true},
		{"lightweight query failed", ModeQuery, func(_ *Clone, h *Heads) { h.Failure = Failed }, QueryFailed, true},
		{"fetch_all_remotes", ModeBatch, func(c *Clone, _ *Heads) { c.FetchAllRemotes = true }, FetchAllRemotes, false},
		{"upstream on another remote", ModeBatch, func(c *Clone, _ *Heads) { c.Local.UpstreamRemote = "upstream" }, OtherRemote, false},
		{"detached HEAD", ModeBatch, func(c *Clone, _ *Heads) {
			c.Local.Branch, c.Local.Detached = "", true
			c.Local.UpstreamRemote, c.Local.UpstreamBranch = "", ""
		}, Detached, false},

		// The maximum age of #428 AC10, MaxAge = 24 h.
		{"just under max age", ModeBatch, func(c *Clone, _ *Heads) { c.LastFetch = now.Add(-24*time.Hour + time.Second) }, Unchanged, true},
		{"exactly max age", ModeBatch, func(c *Clone, _ *Heads) { c.LastFetch = now.Add(-24 * time.Hour) }, MaxAge, false},
		{"past max age", ModeBatch, func(c *Clone, _ *Heads) { c.LastFetch = now.Add(-48 * time.Hour) }, MaxAge, false},
		{"never fetched", ModeQuery, func(c *Clone, _ *Heads) { c.LastFetch = time.Time{} }, MaxAge, false},
		{"past max age without a token", ModeFetch, func(c *Clone, _ *Heads) { c.LastFetch = now.Add(-25 * time.Hour) }, MaxAge, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clone, heads := synced()
			if tc.edit != nil {
				tc.edit(&clone, &heads)
			}
			in := Input{
				Now:      now,
				Settings: Settings{MaxAge: 24 * time.Hour, IdleSweep: true, IdleAge: 2 * time.Hour},
				Accounts: map[string]Mode{"acct": tc.mode},
				Clones:   []Clone{clone},
			}
			src := &fakeSources{heads: map[string]Heads{clone.ID: heads}, batches: map[string]int{}}
			got := Check(context.Background(), in, src)
			if len(got) != 1 || got[0].ID != clone.ID || got[0].Reason != tc.want {
				t.Fatalf("decision = %+v, want %v", got, tc.want)
			}
			probed := src.queries+len(src.batches) > 0
			if probed != tc.probes {
				t.Errorf("probed = %v, want %v", probed, tc.probes)
			}
			if tc.mode == ModeBatch && tc.probes && src.queries != 0 {
				t.Error("a batch account must not use lightweight queries")
			}
			if tc.mode == ModeQuery && len(src.batches) != 0 {
				t.Error("a query account must not use the batch API")
			}
		})
	}

	// Every fetch reason above is distinct and named.
	seen := map[string]bool{}
	for _, tc := range cases {
		seen[tc.want.String()] = true
	}
	for r := Unchanged; r <= Detached; r++ {
		// The idle sweep decides its clones itself (NextSweep).
		if r != IdleSweep && !seen[r.String()] {
			t.Errorf("no case covers %v", r)
		}
	}
}

func TestMaxAgeOff(t *testing.T) {
	clone, heads := synced()
	clone.LastFetch = time.Time{}
	in := Input{Now: now, Accounts: map[string]Mode{"acct": ModeBatch}, Clones: []Clone{clone}}
	got := Check(context.Background(), in, &fakeSources{heads: map[string]Heads{clone.ID: heads}, batches: map[string]int{}})
	if got[0].Reason != Unchanged {
		t.Errorf("with MaxAge 0 = %v, want unchanged", got[0].Reason)
	}
}

func TestPlanGroupsByAccount(t *testing.T) {
	var clones []Clone
	heads := map[string]Heads{}
	for i, acct := range []string{"a", "b", "a", "q", "q", "none"} {
		c, h := synced()
		c.ID, c.Account = acct+string(rune('0'+i)), acct
		clones = append(clones, c)
		heads[c.ID] = h
	}
	in := Input{Now: now, Accounts: map[string]Mode{"a": ModeBatch, "b": ModeBatch, "q": ModeQuery, "none": ModeFetch}, Clones: clones}
	p := Plan(in)
	if len(p.Batches["a"]) != 2 || len(p.Batches["b"]) != 1 || len(p.Queries) != 2 {
		t.Fatalf("plan = %+v", p)
	}
	if q := p.Batches["a"][0]; q.Account != "a" || q.Repo != "o/repo" || !slices.Equal(q.Branches, []string{"feature"}) {
		t.Errorf("query = %+v", q)
	}
	src := &fakeSources{heads: heads, batches: map[string]int{}}
	got := Check(context.Background(), in, src)
	if src.batches["a"] != 1 || src.batches["b"] != 1 || src.queries != 2 {
		t.Errorf("calls: batches %v, queries %d", src.batches, src.queries)
	}
	var ids []string
	for _, d := range got {
		ids = append(ids, d.ID)
	}
	if !slices.Equal(ids, []string{"a0", "b1", "a2", "q3", "q4", "none5"}) {
		t.Errorf("decisions not in fleet order: %v", ids)
	}
	if got[5].Reason != NoToken {
		t.Errorf("no-token account = %v", got[5].Reason)
	}
	// A queried clone the source did not answer fetches.
	if d := p.Decide(map[string]Heads{}); d[0].Reason != ProviderFailed || d[3].Reason != QueryFailed {
		t.Errorf("unanswered = %v / %v", d[0].Reason, d[3].Reason)
	}
}

func TestReasonOrder(t *testing.T) {
	if Unchanged.Fetch() || !Changed.Fetch() {
		t.Error("Fetch")
	}
	for _, r := range []Reason{Changed, BranchMissing, MissingLocalRef} {
		if r.Fallback() || r.Priority() <= ProviderFailed.Priority() {
			t.Errorf("%v must outrank fallbacks", r)
		}
	}
	if !(ProviderFailed.Priority() > MaxAge.Priority() && MaxAge.Priority() > IdleSweep.Priority() && IdleSweep.Priority() > Unchanged.Priority()) {
		t.Error("priority order")
	}
	if !Detached.Fallback() || !NoToken.Fallback() || MaxAge.Fallback() {
		t.Error("Fallback")
	}
}

// TestPolicyImportsNoMechanism keeps the policy free of processes and HTTP:
// neither it nor anything it imports may reach os/exec, net/http, pkg/git or
// pkg/provider. The probe adapter is the positive control: it must.
func TestPolicyImportsNoMechanism(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatal("the go command is needed to list dependencies")
	}
	deps := func(pkg string) []string {
		out, err := exec.Command(goBin, "list", "-deps", pkg).Output()
		if err != nil {
			t.Fatalf("go list %s: %v", pkg, err)
		}
		return strings.Fields(string(out))
	}
	forbidden := []string{"os/exec", "net/http", "github.com/LuisPalacios/gitbox/pkg/git", "github.com/LuisPalacios/gitbox/pkg/provider"}
	policy := deps("github.com/LuisPalacios/gitbox/pkg/freshness")
	for _, f := range forbidden {
		if slices.Contains(policy, f) {
			t.Errorf("pkg/freshness depends on %s", f)
		}
	}
	adapter := deps("github.com/LuisPalacios/gitbox/pkg/freshness/probe")
	for _, f := range forbidden {
		if !slices.Contains(adapter, f) {
			t.Errorf("positive control: probe should depend on %s", f)
		}
	}
}

// TestNextSweep: the idle sweep takes one clone at a time in fleet order,
// resumes after the last one, skips clones fetched within the idle age and
// clones with a lock file, and says how long to wait when none is due.
func TestNextSweep(t *testing.T) {
	on := Settings{MaxAge: 24 * time.Hour, IdleSweep: true, IdleAge: time.Hour}
	old, fresh := now.Add(-2*time.Hour), now.Add(-20*time.Minute)
	fleet := []SweepClone{{ID: "a", LastFetch: old}, {ID: "b", LastFetch: fresh}, {ID: "c", LastFetch: old, Locked: true}, {ID: "d"}}
	cases := []struct {
		name   string
		s      Settings
		clones []SweepClone
		after  string
		want   Sweep
	}{
		{"from the start", on, fleet, "", Sweep{ID: "a"}},
		{"resumes after the cursor, skipping fresh and locked", on, fleet, "a", Sweep{ID: "d"}},
		{"wraps around", on, fleet, "d", Sweep{ID: "a"}},
		{"an unknown cursor starts over", on, fleet, "gone", Sweep{ID: "a"}},
		{"nothing due waits for the first one", on, []SweepClone{{ID: "b", LastFetch: fresh}, {ID: "e", LastFetch: now.Add(-50 * time.Minute)}}, "", Sweep{Wait: 10 * time.Minute}},
		{"a locked clone is retried later", on, []SweepClone{{ID: "c", LastFetch: old, Locked: true}, {ID: "b", LastFetch: fresh}}, "", Sweep{Wait: SweepRetry}},
		{"a clone skipped a moment ago waits out the retry", on, []SweepClone{{ID: "a", LastFetch: old, Skipped: now.Add(-10 * time.Second)}, {ID: "b", LastFetch: fresh}}, "", Sweep{Wait: SweepRetry - 10*time.Second}},
		{"a skip older than the retry no longer holds the clone", on, []SweepClone{{ID: "a", LastFetch: old, Skipped: now.Add(-SweepRetry)}}, "a", Sweep{ID: "a"}},
		{"a skip does not make a fresh clone due early", on, []SweepClone{{ID: "e", LastFetch: now.Add(-50 * time.Minute), Skipped: now.Add(-SweepRetry)}}, "", Sweep{Wait: 10 * time.Minute}},
		{"sweep off", Settings{MaxAge: 24 * time.Hour, IdleAge: time.Hour}, fleet, "", Sweep{}},
		{"no clone", on, nil, "", Sweep{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NextSweep(now, tc.s, tc.clones, tc.after); got != tc.want {
				t.Errorf("NextSweep = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The quick check never decides IdleSweep, even with the sweep on and a
// clone past the idle age: only NextSweep picks those, one at a time.
func TestQuickCheckLeavesTheSweepToNextSweep(t *testing.T) {
	clone, heads := synced()
	clone.LastFetch = now.Add(-3 * time.Hour)
	in := Input{Now: now, Settings: Settings{MaxAge: 24 * time.Hour, IdleSweep: true, IdleAge: time.Hour},
		Accounts: map[string]Mode{"acct": ModeBatch}, Clones: []Clone{clone}}
	got := Check(context.Background(), in, &fakeSources{heads: map[string]Heads{clone.ID: heads}, batches: map[string]int{}})
	if got[0].Reason != Unchanged {
		t.Errorf("quick check = %v, want unchanged", got[0].Reason)
	}
}

func TestIdleAgeFor(t *testing.T) {
	for maxAge, want := range map[time.Duration]time.Duration{
		0: DefaultIdleAge, time.Hour: 30 * time.Minute, 6 * time.Hour: DefaultIdleAge, 24 * time.Hour: DefaultIdleAge,
	} {
		if got := IdleAgeFor(maxAge); got != want {
			t.Errorf("IdleAgeFor(%v) = %v, want %v", maxAge, got, want)
		}
	}
}
