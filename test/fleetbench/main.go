// Command fleetbench measures what a refresh and a Fetch all cost on a
// fixture fleet (#432): wall time, the git processes gitbox starts (from
// Git's own trace2 events), the network fetches and pack transfers that
// reach the servers, the provider requests and the SSH connections.
//
// It drives the real session code through gitbox-server (the gitboxserver
// build of cmd/gui) over pkg/rpc, and runs every server in its own
// process on loopback: a fake provider API with git smart HTTP per
// server, one of which can turn into a blackhole, and a fake SSH git host.
// scripts/demo-fleet/refresh-bench.sh builds and runs it; docs/testing.md
// describes the report.
//
//	fleetbench -size 50 -dir EMPTY_DIR -server PATH/TO/gitbox-server [-runs 2] [-skip fetch-blackhole] [-json FILE]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"
)

// Two runs agree on wall time when they differ by at most
// max(toleranceMS, toleranceFraction of the slower one).
const (
	toleranceMS       = 300
	toleranceFraction = 0.20
)

// report is the whole output, as -json writes it. It holds no path.
type report struct {
	Header     header      `json:"header"`
	Runs       []runResult `json:"runs"`
	Comparison []string    `json:"comparisonFailures"`
	Compared   bool        `json:"compared"`
}

type header struct {
	Clones        int            `json:"clones"`
	Accounts      map[string]int `json:"accounts"`
	Changed       int            `json:"changedClones"`
	Git           string         `json:"git"`
	SSH           string         `json:"ssh"`
	OS            string         `json:"os"`
	CPUs          int            `json:"cpus"`
	ServerVersion string         `json:"serverVersion"`
	Tolerance     string         `json:"wallTolerance"`
	Repeat        int            `json:"repeat"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("fleetbench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o options
	var skip string
	fs.IntVar(&o.size, "size", 50, "clones in the fleet: 50, 200 or 500")
	fs.StringVar(&o.dir, "dir", "", "an empty directory for the fixtures")
	fs.StringVar(&o.server, "server", "", "the gitbox-server binary to measure")
	fs.IntVar(&o.runs, "runs", 2, "runs, each on a fresh fixture")
	fs.IntVar(&o.repeat, "repeat", 3, "repetitions of each phase but warmup and fetch-blackhole; wall time is the fastest")
	fs.StringVar(&skip, "skip", "", "comma-separated phases to leave out: "+strings.Join(allPhases, ", "))
	fs.StringVar(&o.jsonOut, "json", "", "also write the report as JSON to this file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !slices.Contains([]int{50, 200, 500}, o.size) || o.dir == "" || o.server == "" || o.runs < 1 || o.repeat < 1 || fs.NArg() > 0 {
		fs.Usage()
		return 2
	}
	o.skip = map[string]bool{}
	for name := range strings.SplitSeq(skip, ",") {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if !slices.Contains(allPhases, name) {
			fmt.Fprintf(stderr, "fleetbench: unknown phase %q\n", name)
			return 2
		}
		o.skip[name] = true
	}
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		fmt.Fprintln(stderr, "fleetbench:", err)
		return 1
	}
	if entries, _ := os.ReadDir(o.dir); len(entries) > 0 {
		fmt.Fprintln(stderr, "fleetbench: the fixture directory must be empty")
		return 2
	}
	var err error
	if o.dir, err = filepath.Abs(o.dir); err != nil {
		fmt.Fprintln(stderr, "fleetbench:", err)
		return 1
	}
	// Resolve symlinks (macOS /var -> /private/var) so the paths ssh
	// prints compare equal to the fixture's.
	if o.dir, err = filepath.EvalSymlinks(o.dir); err != nil {
		fmt.Fprintln(stderr, "fleetbench:", err)
		return 1
	}

	rep := report{}
	for i := 1; i <= o.runs; i++ {
		r, err := runOnce(o, i, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "fleetbench: run %d: %v\n", i, err)
			return 1
		}
		rep.Runs = append(rep.Runs, r)
	}
	accts := split(o.size)
	rep.Header = header{
		Clones: o.size, Accounts: map[string]int{}, Changed: len(changedRepos(accts)),
		Git: serverGitVersion(&fixture{dir: filepath.Join(o.dir, "run-1")}), SSH: firstLine("ssh", "-V"),
		OS: runtime.GOOS + "/" + runtime.GOARCH, CPUs: runtime.NumCPU(),
		ServerVersion: firstLine(o.server, "--version"),
		Tolerance:     fmt.Sprintf("max(%d ms, %.0f%%)", toleranceMS, toleranceFraction*100),
		Repeat:        o.repeat,
	}
	for _, a := range accts {
		rep.Header.Accounts[a.key] = a.clones
	}
	if len(rep.Runs) >= 2 {
		rep.Compared = true
		rep.Comparison = compareRuns(rep.Runs[0], rep.Runs[1])
	}
	printReport(stdout, rep)
	if o.jsonOut != "" {
		data, err := json.MarshalIndent(rep, "", "  ")
		if err == nil {
			err = os.WriteFile(o.jsonOut, append(data, '\n'), 0o600)
		}
		if err != nil {
			fmt.Fprintln(stderr, "fleetbench:", err)
			return 1
		}
	}
	for _, r := range rep.Runs {
		if len(r.Checks) > 0 {
			return 1
		}
	}
	if len(rep.Comparison) > 0 {
		return 1
	}
	return 0
}

// stableCounts is what two runs of the same fleet must agree on exactly:
// every count that does not depend on timing.
type stableCounts struct {
	Git            gitCounts
	NetworkFetches int
	PackTransfers  int
	API            map[string]map[string]int
	Unknown        map[string]map[string]int
	LsRefs         map[string]int
	// SSH is upload-packs, packs and the credential checks' shells. The
	// fetch connections are compared apart, as a bound (sshFetchAgree).
	SSH     [3]int
	States  map[string]int
	Results [][4]int
}

func stable(p phaseResult) stableCounts {
	s := stableCounts{Git: p.Git, NetworkFetches: p.NetworkFetches, PackTransfers: p.PackTransfers,
		API: map[string]map[string]int{}, Unknown: map[string]map[string]int{}, LsRefs: map[string]int{}, States: p.States,
		SSH: [3]int{p.SSH.UploadPacks, p.SSH.Packs, p.SSH.Shells}}
	for name, c := range p.Servers {
		s.API[name], s.Unknown[name], s.LsRefs[name] = c.API, c.Unknown, c.LsRefs
	}
	for _, c := range p.Completion {
		s.Results = append(s.Results, [4]int{c.Clones, c.Done, c.Failed, c.Skipped})
	}
	return s
}

// compareRuns lists where two runs disagree: a count that differs, or a
// wall time outside the tolerance.
func compareRuns(a, b runResult) []string {
	var out []string
	if len(a.Phases) != len(b.Phases) {
		return []string{"the runs measured different phases"}
	}
	for i := range a.Phases {
		pa, pb := a.Phases[i], b.Phases[i]
		ja, _ := json.Marshal(stable(pa))
		jb, _ := json.Marshal(stable(pb))
		if string(ja) != string(jb) || !sshFetchAgree(append(slices.Clone(sshFetchRuns(pa)), sshFetchRuns(pb)...), perHostFetchLimit) {
			out = append(out, pa.Name+": counts differ")
		}
		// The warmup is one cold pass with one-time writes: it is
		// compared on its counts only.
		if pa.Name != phaseWarmup && !withinTolerance(pa.WallMS, pb.WallMS) {
			out = append(out, fmt.Sprintf("%s: wall %d ms vs %d ms is outside the tolerance", pa.Name, pa.WallMS, pb.WallMS))
		}
	}
	return out
}

func withinTolerance(a, b int64) bool {
	diff := max(a-b, b-a)
	return float64(diff) <= max(float64(toleranceMS), toleranceFraction*float64(max(a, b)))
}

func printReport(w io.Writer, rep report) {
	h := rep.Header
	fmt.Fprintf(w, "fleetbench: %d clones (", h.Clones)
	for i, k := range slices.Sorted(maps.Keys(h.Accounts)) {
		if i > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "%s %d", k, h.Accounts[k])
	}
	fmt.Fprintf(w, "), %d changed upstream, wall ms is the fastest of %d repetitions\n", h.Changed, h.Repeat)
	fmt.Fprintf(w, "git %s, %s, %s, %d CPUs, gitbox-server %s\n", h.Git, h.SSH, h.OS, h.CPUs, h.ServerVersion)
	for _, r := range rep.Runs {
		fmt.Fprintf(w, "\nrun %d (git processes before the first phase: %d)\n", r.Index, r.Startup)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
		fmt.Fprintln(tw, "phase\twall ms\tgit top\tgit all\tgit fetch\tnet fetches\tpacks\tapi\tbranch-head\tssh conns\tssh max\t")
		for _, p := range r.Phases {
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n", p.Name, p.WallMS, p.Git.Top, p.Git.All, p.Git.Fetch,
				p.NetworkFetches, p.PackTransfers, p.APIRequests, p.BranchHeadRequests, p.SSH.Connections, p.SSH.MaxConcurrent)
		}
		_ = tw.Flush()
		for _, p := range r.Phases {
			if len(p.WallRunsMS) > 1 {
				fmt.Fprintf(w, "  %s: wall ms of each repetition %v\n", p.Name, p.WallRunsMS)
			}
			fmt.Fprintf(w, "  %s: git commands %s\n", p.Name, commandSummary(p.Git.ByCommand))
			if api := apiSummary(p.Servers); api != "" {
				fmt.Fprintf(w, "  %s: provider %s\n", p.Name, api)
			}
			if len(p.States) > 0 {
				fmt.Fprintf(w, "  %s: states %s\n", p.Name, commandSummary(p.States))
			}
			if line := sshFetchLine(p); line != "" {
				fmt.Fprintf(w, "  %s: %s\n", p.Name, line)
			}
			if p.Name == phaseFetchBlackhole || p.Name == phaseFetchChanged {
				for _, c := range p.Completion {
					fmt.Fprintf(w, "  %s: %s %s/%s %d clones: %d done, %d failed, %d skipped, first %d ms, last %d ms\n",
						p.Name, c.Account, c.Host, c.Transport, c.Clones, c.Done, c.Failed, c.Skipped, c.FirstMS, c.LastMS)
				}
			}
		}
		for _, c := range r.Checks {
			fmt.Fprintf(w, "  CHECK FAILED: %s\n", c)
		}
	}
	if rep.Compared {
		if len(rep.Comparison) == 0 {
			fmt.Fprintf(w, "\nruns 1 and 2: identical counts, wall times within %s\n", h.Tolerance)
		} else {
			fmt.Fprintf(w, "\nruns 1 and 2 disagree (tolerance %s):\n", h.Tolerance)
			for _, c := range rep.Comparison {
				fmt.Fprintf(w, "  %s\n", c)
			}
		}
	}
}

func commandSummary(m map[string]int) string {
	parts := make([]string, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}

func apiSummary(servers map[string]serverCounts) string {
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(servers)) {
		c := servers[name]
		if len(c.API) == 0 {
			continue
		}
		s := name + " [" + commandSummary(c.API)
		if len(c.Unknown) > 0 {
			s += "; unserved " + commandSummary(c.Unknown)
		}
		parts = append(parts, s+"]")
	}
	return strings.Join(parts, " ")
}
