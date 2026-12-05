package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

func TestStatusFreshness_FetchedRefsNeedACompatibleStatusSweep(t *testing.T) {
	app, _ := refreshTestApp(t, 1)
	defer app.stopRefresh()
	const source, repo = "source-a", "org/repo-0"
	snapshot := app.snapshotRefreshConfig()
	path := status.RepoPath(snapshot, source, repo, snapshot.Sources[source].Repos[repo])
	checked := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rows := []StatusResult{{Source: source, Repo: repo, Account: "account-a", Path: path, State: "behind"}}

	app.recordFetchStatus(snapshot, source, repo, false, checked)
	rows[0].sweepStarted = checked.Add(-time.Second)
	if got := app.overlayStatus(rows)[0].CheckedAt; got != "" {
		t.Fatalf("a fetch newer than the sweep gave the older status a timestamp: %q", got)
	}

	rows[0].sweepStarted = checked.Add(time.Second)
	want := checked.Format(time.RFC3339)
	if got := app.overlayStatus(rows)[0].CheckedAt; got != want {
		t.Fatalf("timestamp = %q, want %q", got, want)
	}

	app.refreshHooks.fetch = func(context.Context, string) (string, error) {
		return "", errors.New("fetch did not complete")
	}
	if err := app.performFetch(app.newOperation(), snapshot, source, repo, path, nil, false); err == nil {
		t.Fatal("expected fetch failure")
	}
	if got := app.overlayStatus(rows)[0].CheckedAt; got != want {
		t.Fatalf("a failed fetch replaced the last checked timestamp with %q", got)
	}

	app.mu.Lock()
	account := app.cfg.Accounts["account-a"]
	account.URL = "https://other.example.invalid"
	app.cfg.Accounts["account-a"] = account
	app.mu.Unlock()
	app.recordFetchStatus(snapshot, source, repo, false, checked.Add(time.Second))
	if got := app.overlayStatus(rows)[0].CheckedAt; got != "" {
		t.Fatalf("status inherited an obsolete provider timestamp: %q", got)
	}
}

func TestStatusFreshness_ConfirmedProbeDatesOnlyExistence(t *testing.T) {
	app, _ := refreshTestApp(t, 1)
	const source, repo = "source-a", "org/repo-0"
	snapshot := app.snapshotRefreshConfig()
	path := status.RepoPath(snapshot, source, repo, snapshot.Sources[source].Repos[repo])
	result := upstreamProbeResult{
		accountKey: "account-a",
		repoKey:    repo,
		exists:     true,
		checkedAt:  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	row := StatusResult{Source: source, Repo: repo, Account: "account-a", Path: path, State: "not cloned"}
	app.cachedStatusConfig = snapshot
	app.cachedStatus = []StatusResult{row}
	if !app.applyUpstreamProbe(snapshot, []upstreamProbeResult{result}, nil) {
		t.Fatal("an existence timestamp should cause a status update")
	}
	result.checkedAt = result.checkedAt.Add(time.Nanosecond)
	if app.applyUpstreamProbe(snapshot, []upstreamProbeResult{result}, nil) {
		t.Fatal("a subsecond change signaled a status update")
	}
	for _, state := range []string{"not cloned", "behind", "diverged", "conflict"} {
		row.State = state
		want := ""
		if state == "not cloned" {
			want = result.checkedAt.Format(time.RFC3339)
		}
		if got := app.overlayStatus([]StatusResult{row})[0].CheckedAt; got != want {
			t.Errorf("%s: checkedAt = %q, want %q", state, got, want)
		}
	}

	result.exists = false
	result.checkedAt = result.checkedAt.Add(time.Second)
	app.applyUpstreamProbe(snapshot, []upstreamProbeResult{result}, nil)
	got := app.overlayStatus([]StatusResult{row})[0]
	if got.State != "upstream gone" || got.CheckedAt != result.checkedAt.Format(time.RFC3339) {
		t.Fatalf("confirmed missing project did not include its upstream check: %#v", got)
	}
}

func TestStatusFreshness_AsyncProbePublishesOnlyVisibleTimestamp(t *testing.T) {
	for _, tc := range []struct {
		name      string
		state     status.State
		stillGone bool
		wantEvent bool
	}{
		{name: "clone without upstream", state: status.NoUpstream},
		{name: "online project", state: status.NotCloned, wantEvent: true},
		{name: "upstream still missing", state: status.NoUpstream, stillGone: true, wantEvent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.stillGone {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, _ = w.Write([]byte("{}"))
			}))
			defer srv.Close()
			const source, repo, account = "source-a", "org/repo-0", "account-a"
			t.Setenv(credential.EnvVarName(account), "fixture-token")
			app, events := refreshTestApp(t, 1)
			defer app.stopRefresh()
			acct := app.cfg.Accounts[account]
			acct.URL, acct.Provider = srv.URL, "github"
			app.cfg.Accounts[account] = acct
			if tc.stillGone {
				app.upstreamGone = map[string]bool{source + "/" + repo: true}
			}
			snapshot := app.snapshotRefreshConfig()
			path := status.RepoPath(snapshot, source, repo, snapshot.Sources[source].Repos[repo])
			app.cachedStatusConfig = snapshot
			app.cachedStatus = []StatusResult{{Source: source, Repo: repo, Account: account, Path: path, State: tc.state.String()}}

			app.probeUpstreamExistenceAsync()
			app.refreshWG.Wait()
			if check := app.statusNetwork[statusRepoKey{source, repo}]; check.existence.IsZero() {
				t.Fatal("the definitive probe did not update its cached time")
			}
			published := events.named("status:updated")
			if !tc.wantEvent {
				if len(published) != 0 {
					t.Fatalf("a timestamp the cloned row cannot show caused %d status updates", len(published))
				}
				return
			}
			if len(published) != 1 {
				t.Fatalf("published %d status updates, want 1", len(published))
			}
			rows := published[0].args[0].([]StatusResult)
			if len(rows) != 1 || rows[0].CheckedAt == "" {
				t.Fatalf("status update omitted the visible check time: %+v", rows)
			}
		})
	}
}

func TestStatusResult_DistinguishesLocalBranchFromUnknownDefault(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input status.RepoStatus
		want  string
	}{
		{"default", status.RepoStatus{IsDefault: true, DefaultKnown: true}, "true"},
		{"feature", status.RepoStatus{IsDefault: false, DefaultKnown: true}, "false"},
		{"unknown", status.RepoStatus{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bytes, err := json.Marshal(toStatusResult(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(bytes, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["isDefault"]); got != tc.want {
				t.Fatalf("isDefault = %q, want %q", got, tc.want)
			}
		})
	}
}

// A detached clone's short commit id reaches the window as "head"; a
// clone on a branch sends none (#569).
func TestStatusResult_CarriesTheDetachedHead(t *testing.T) {
	for _, tc := range []struct {
		input status.RepoStatus
		want  string
	}{
		{status.RepoStatus{Branch: "(detached)", Head: "1a2b3c4"}, `"1a2b3c4"`},
		{status.RepoStatus{Branch: "main"}, ""},
	} {
		bytes, err := json.Marshal(toStatusResult(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(bytes, &fields); err != nil {
			t.Fatal(err)
		}
		if got := string(fields["head"]); got != tc.want {
			t.Fatalf("%s: head = %q, want %q", tc.input.Branch, got, tc.want)
		}
	}
}

// A branch without upstream says so in "noUpstream"; one that follows its
// upstream leaves the field out, which keeps the old meaning (#569).
func TestStatusResult_CarriesNoUpstream(t *testing.T) {
	for _, tc := range []struct {
		input status.RepoStatus
		want  string
	}{
		{status.RepoStatus{Branch: "spike", State: status.Dirty, NoUpstream: true}, "true"},
		{status.RepoStatus{Branch: "main", State: status.Dirty}, ""},
	} {
		bytes, err := json.Marshal(toStatusResult(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(bytes, &fields); err != nil {
			t.Fatal(err)
		}
		if got := string(fields["noUpstream"]); got != tc.want {
			t.Fatalf("%s: noUpstream = %q, want %q", tc.input.Branch, got, tc.want)
		}
	}
}

// A record never goes backwards: a quick check that began before a fetch
// cannot undo what the fetch found, neither the upstream gone nor the time
// of the check, while a newer one applies.
func TestStatusFreshness_RecordNeverGoesBackwards(t *testing.T) {
	app, _ := refreshTestApp(t, 1)
	defer app.stopRefresh()
	const source, repo = "source-a", "org/repo-0"
	snapshot := app.snapshotRefreshConfig()
	key := statusRepoKey{source, repo}
	early := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Minute)

	app.recordFetchStatus(snapshot, source, repo, true, late)
	app.recordNetworkCheck(snapshot, source, repo, false, true, early)
	app.mu.Lock()
	gone, check := app.upstreamGone[source+"/"+repo], app.statusNetwork[key]
	app.mu.Unlock()
	if !gone || !check.existence.Equal(late) {
		t.Fatalf("an older quick check overwrote the newer fetch: gone %v, existence %v", gone, check.existence)
	}

	app.recordNetworkCheck(snapshot, source, repo, false, true, late.Add(time.Minute))
	app.mu.Lock()
	gone, check = app.upstreamGone[source+"/"+repo], app.statusNetwork[key]
	app.mu.Unlock()
	if gone || !check.existence.Equal(late.Add(time.Minute)) || !check.refs.Equal(late.Add(time.Minute)) {
		t.Fatalf("a newer check did not apply: gone %v, %+v", gone, check)
	}
}
