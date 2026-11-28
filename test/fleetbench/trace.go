package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// gitProc is one git process, as its trace2 events describe it.
type gitProc struct {
	sid   string
	start time.Time
	name  string // cmd_name, or "?" when the process never named itself
	// top is true for a process gitbox started; false for one git started.
	top bool
	// sshChildren is how many ssh transports the process started.
	sshChildren int
}

// traceEvent is the part of a trace2 event the benchmark reads.
type traceEvent struct {
	Event      string `json:"event"`
	SID        string `json:"sid"`
	Time       string `json:"time"`
	Name       string `json:"name"`
	ChildClass string `json:"child_class"`
}

// readTraces reads every trace2 event file under dir. GIT_TRACE2_EVENT
// pointing at a directory makes git write one file per process.
func readTraces(dir string) ([]gitProc, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	byID := map[string]*gitProc{}
	var order []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		err = parseTrace(f, byID, &order)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
	}
	procs := make([]gitProc, 0, len(order))
	for _, sid := range order {
		if p := byID[sid]; !p.start.IsZero() {
			procs = append(procs, *p)
		}
	}
	return procs, nil
}

// parseTrace adds the processes of one event stream to byID.
func parseTrace(r io.Reader, byID map[string]*gitProc, order *[]string) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var ev traceEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.SID == "" {
			continue
		}
		p := byID[ev.SID]
		if p == nil {
			p = &gitProc{sid: ev.SID, name: "?", top: !strings.Contains(ev.SID, "/")}
			byID[ev.SID] = p
			*order = append(*order, ev.SID)
		}
		switch ev.Event {
		case "start":
			if t, err := time.Parse(time.RFC3339Nano, ev.Time); err == nil {
				p.start = t
			}
		case "cmd_name":
			p.name = ev.Name
		case "child_start":
			if ev.ChildClass == "transport/ssh" {
				p.sshChildren++
			}
		}
	}
	return sc.Err()
}

// gitCounts is what the trace says about one phase.
type gitCounts struct {
	// Top is the number of git processes gitbox started.
	Top int `json:"top"`
	// All includes the processes git started itself.
	All int `json:"all"`
	// Fetch is the number of git fetch processes gitbox started.
	Fetch int `json:"fetch"`
	// RemoteHTTP is the number of HTTP transports (git remote-http).
	RemoteHTTP int `json:"remoteHttp"`
	// SSHTransports is the number of ssh transports git started.
	SSHTransports int `json:"sshTransports"`
	// ByCommand counts the top-level processes by command name.
	ByCommand map[string]int `json:"byCommand"`
}

// tally counts the processes that started in [from, to).
func tally(procs []gitProc, from, to time.Time) gitCounts {
	c := gitCounts{ByCommand: map[string]int{}}
	for _, p := range procs {
		if p.start.Before(from) || !p.start.Before(to) {
			continue
		}
		c.All++
		c.SSHTransports += p.sshChildren
		if p.name == "remote-curl" {
			c.RemoteHTTP++
		}
		if !p.top {
			continue
		}
		c.Top++
		c.ByCommand[p.name]++
		if p.name == "fetch" {
			c.Fetch++
		}
	}
	return c
}

// outside counts the processes that started in none of the windows.
func outside(procs []gitProc, windows [][2]time.Time) int {
	n := 0
	for _, p := range procs {
		in := false
		for _, w := range windows {
			if !p.start.Before(w[0]) && p.start.Before(w[1]) {
				in = true
				break
			}
		}
		if !in {
			n++
		}
	}
	return n
}
