package main

import (
	"strings"
	"testing"
	"time"
)

// Trace2 events become processes: top-level ones are those gitbox started,
// children carry their parent's SID, and only the start time places a
// process in a phase.
func TestParseTraceAndTally(t *testing.T) {
	events := strings.Join([]string{
		`{"event":"version","sid":"A","time":"2026-11-28T10:00:00.100000Z"}`,
		`{"event":"start","sid":"A","time":"2026-11-28T10:00:00.100000Z","argv":["git","fetch"]}`,
		`{"event":"cmd_name","sid":"A","name":"fetch","hierarchy":"fetch"}`,
		`{"event":"child_start","sid":"A","child_class":"transport/ssh","argv":["ssh"]}`,
		`{"event":"start","sid":"A/B","time":"2026-11-28T10:00:00.200000Z"}`,
		`{"event":"cmd_name","sid":"A/B","name":"remote-curl"}`,
		`{"event":"start","sid":"C","time":"2026-11-28T10:00:01.500000Z"}`,
		`{"event":"cmd_name","sid":"C","name":"status"}`,
		`not json`,
		`{"event":"cmd_name","sid":"D","name":"config"}`,
	}, "\n")
	byID := map[string]*gitProc{}
	var order []string
	if err := parseTrace(strings.NewReader(events), byID, &order); err != nil {
		t.Fatal(err)
	}
	var procs []gitProc
	for _, sid := range order {
		if p := byID[sid]; !p.start.IsZero() {
			procs = append(procs, *p)
		}
	}
	if len(procs) != 3 {
		t.Fatalf("%d processes, want 3 (D has no start event)", len(procs))
	}
	base := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := tally(procs, base, base.Add(time.Second))
	if c.Top != 1 || c.All != 2 || c.Fetch != 1 || c.RemoteHTTP != 1 || c.SSHTransports != 1 || c.ByCommand["fetch"] != 1 {
		t.Errorf("first second = %+v", c)
	}
	if c := tally(procs, base.Add(time.Second), base.Add(2*time.Second)); c.Top != 1 || c.ByCommand["status"] != 1 {
		t.Errorf("second second = %+v", c)
	}
	if n := outside(procs, [][2]time.Time{{base, base.Add(time.Second)}}); n != 1 {
		t.Errorf("%d processes outside the window, want 1", n)
	}
}

func TestWithinTolerance(t *testing.T) {
	for _, tc := range []struct {
		a, b int64
		want bool
	}{
		{1000, 1250, true},     // 250 ms: inside the floor
		{1000, 1400, false},    // 400 ms over 1.4 s: more than both
		{10000, 12000, true},   // 2 s is 16.7% of 12 s
		{10000, 13000, false},  // 3 s is 23% of 13 s
		{120000, 121000, true}, // the blackhole phase
	} {
		if got := withinTolerance(tc.a, tc.b); got != tc.want {
			t.Errorf("withinTolerance(%d, %d) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// Two runs are compared on every count that does not depend on timing:
// the concurrency peak and the held connections may differ.
func TestCompareRuns(t *testing.T) {
	phase := func(fetch, maxConc, held int) phaseResult {
		return phaseResult{
			Name: phaseFetchUnchanged, WallMS: 1000,
			Git:     gitCounts{Top: 5, Fetch: fetch, ByCommand: map[string]int{"fetch": fetch}},
			Servers: map[string]serverCounts{"main": {Adverts: fetch, API: map[string]int{"user": 1}, Held: held}},
			SSH:     sshCounts{Connections: 2, MaxConcurrent: maxConc},
		}
	}
	a := runResult{Phases: []phaseResult{phase(3, 1, 0)}}
	if diff := compareRuns(a, runResult{Phases: []phaseResult{phase(3, 2, 7)}}); len(diff) != 0 {
		t.Errorf("timing-only differences reported: %v", diff)
	}
	if diff := compareRuns(a, runResult{Phases: []phaseResult{phase(4, 1, 0)}}); len(diff) != 1 {
		t.Errorf("a count difference gave %v", diff)
	}
	slow := phase(3, 1, 0)
	slow.WallMS = 5000
	if diff := compareRuns(a, runResult{Phases: []phaseResult{slow}}); len(diff) != 1 {
		t.Errorf("a slow phase gave %v", diff)
	}
	warm, warmSlow := phase(3, 1, 0), phase(3, 1, 0)
	warm.Name, warmSlow.Name, warmSlow.WallMS = phaseWarmup, phaseWarmup, 5000
	if diff := compareRuns(runResult{Phases: []phaseResult{warm}}, runResult{Phases: []phaseResult{warmSlow}}); len(diff) != 0 {
		t.Errorf("the warmup's wall time was compared: %v", diff)
	}
}

func TestCheckRun(t *testing.T) {
	ok := runResult{Phases: []phaseResult{
		{Name: phaseStatus, States: map[string]int{"clean": 4}},
		{Name: phaseFetchChanged, PackTransfers: 2, SSH: sshCounts{Connections: 1, UploadPacks: 1}},
		{Name: phaseStatusChanged, States: map[string]int{"clean": 2, "behind": 2}},
		{Name: phaseFetchBlackhole, Failed: true, Completion: []completion{
			{Account: acctMain, Clones: 3, Done: 3}, {Account: acctFar, Clones: 1, Failed: 1},
		}},
	}}
	if bad := checkRun(ok, map[string]int{acctMain: 2}, 4); len(bad) != 0 {
		t.Errorf("a good run failed: %v", bad)
	}
	broken := runResult{Phases: []phaseResult{
		{Name: phaseFetchChanged, PackTransfers: 1},
		{Name: phaseFetchBlackhole, Completion: []completion{{Account: acctMain, Clones: 3, Done: 2}}},
	}}
	if bad := checkRun(broken, map[string]int{acctMain: 3}, 4); len(bad) != 3 {
		t.Errorf("want the pack, blackhole and ssh failures, got %v", bad)
	}
	waited := runResult{Phases: []phaseResult{
		{Name: phaseFetchChanged, PackTransfers: 3, SSH: sshCounts{Connections: 1, UploadPacks: 1}},
		{Name: phaseFetchBlackhole, WallMS: 120000, Completion: []completion{{Account: acctMain, Clones: 3, Done: 3, LastMS: 120000}}},
	}}
	if bad := checkRun(waited, map[string]int{acctMain: 3}, 4); len(bad) != 2 {
		t.Errorf("a healthy account that waited on the blackhole: want its finish and the phase flagged, got %v", bad)
	}
}

func TestRouteShapeHidesRepositoryNames(t *testing.T) {
	if got := routeShape([]string{"repos", "bench", "main-001", "branches", "main"}); got != "/repos/*/*/branches/main" {
		t.Errorf("routeShape = %q", got)
	}
}

func TestSplitCoversEverySize(t *testing.T) {
	for _, size := range []int{50, 200, 500} {
		total := 0
		for _, a := range split(size) {
			total += a.clones
		}
		if total != size {
			t.Errorf("split(%d) has %d clones", size, total)
		}
		if n := len(changedRepos(split(size))); n != 5 {
			t.Errorf("split(%d) changes %d clones, want 5", size, n)
		}
	}
}

// Repetitions fold into one phase with the fastest wall time, and a
// repetition that counts differently is reported.
func TestMergeSamples(t *testing.T) {
	sample := func(name string, wall int64, fetch int) phaseResult {
		return phaseResult{Name: name, WallMS: wall, Git: gitCounts{Fetch: fetch, ByCommand: map[string]int{}}}
	}
	phases, bad := mergeSamples([]phaseResult{
		sample(phaseWarmup, 900, 3),
		sample(phaseFetchUnchanged, 300, 3), sample(phaseFetchUnchanged, 100, 3), sample(phaseFetchUnchanged, 200, 3),
		sample(phaseStatus, 50, 0), sample(phaseStatus, 70, 1),
	})
	if len(phases) != 3 || phases[1].WallMS != 100 || len(phases[1].WallRunsMS) != 3 || phases[2].WallMS != 50 {
		t.Errorf("phases = %+v", phases)
	}
	if len(bad) != 1 || !strings.Contains(bad[0], phaseStatus) {
		t.Errorf("mismatches = %v", bad)
	}
}
