package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/heal"
	"github.com/LuisPalacios/gitbox/pkg/provider"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

type refreshTestEvents = recordingSink

// fetchAllRepos is a Fetch all on the session the window shows, joining
// the active cycle as the top bar does.
func (a *App) fetchAllRepos() error { return a.be().FetchAllRepos() }

func refreshTestApp(t *testing.T, count int) (*App, *refreshTestEvents) {
	t.Helper()
	root := t.TempDir()
	repos := make(map[string]config.Repo, count)
	order := make([]string, 0, count)
	for i := range count {
		name := fmt.Sprintf("org/repo-%d", i)
		path := filepath.Join(root, fmt.Sprintf("clone-%d", i))
		if err := os.MkdirAll(filepath.Join(path, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		repos[name] = config.Repo{CloneFolder: path}
		order = append(order, name)
	}
	cfg := &config.Config{
		Version: config.CurrentVersion,
		Global:  config.GlobalConfig{Roots: []string{root}},
		Accounts: map[string]config.Account{
			"account-a": {DefaultCredentialType: "token", URL: "https://example.invalid"},
		},
		Sources: map[string]config.Source{
			"source-a": {Account: "account-a", Repos: repos, RepoOrder: order},
		},
		SourceOrder: []string{"source-a"},
	}
	events := &refreshTestEvents{}
	a := newTestApp(
		withCfg(cfg),
		withEvents(events),
		withRefreshHooks(&refreshHooks{
			status: func(cfg *config.Config) []status.RepoStatus {
				var results []status.RepoStatus
				for source, src := range cfg.Sources {
					for repo := range src.Repos {
						results = append(results, status.RepoStatus{Source: source, Repo: repo, State: status.Clean})
					}
				}
				return results
			},
			fetch: func(context.Context, string) (string, error) { return "", nil },
			pullCheck: func(context.Context, string) (git.PullSkipReason, git.RepoStatus, error) {
				return "", git.RepoStatus{Behind: 1}, nil
			},
			heal: func(*config.Config, string, string) heal.Report { return heal.Report{} },
			credential: func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
				return refreshCredentialOK()
			},
		}),
	)
	return a, events
}

func refreshCredentialOK() credential.StatusResult {
	return credential.StatusResult{Primary: credential.StatusOK, PAT: credential.StatusOK, Overall: credential.StatusOK}
}

func TestRefresh_ConcurrentFetchAllSharesCompleteCycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 1)
		defer a.stopRefresh()
		release := make(chan struct{})
		var fetches, checks atomic.Int32
		a.refreshHooks.fetch = func(context.Context, string) (string, error) {
			fetches.Add(1)
			<-release
			return "", nil
		}
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			checks.Add(1)
			return refreshCredentialOK()
		}
		results := make(chan error, 20)
		for range 20 {
			go func() { results <- a.fetchAllRepos() }()
		}
		synctest.Wait()
		if fetches.Load() != 1 || len(events.named("fetch:allstart")) != 1 || len(events.named("fetch:alldone")) != 0 {
			t.Fatalf("overlapping callers did not share active work: fetches=%d events=%v", fetches.Load(), events.events)
		}
		close(release)
		synctest.Wait()
		for range 20 {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}
		if fetches.Load() != 1 || checks.Load() != 1 || len(events.named("fetch:alldone")) != 1 || len(events.named("credentials:updated")) != 1 {
			t.Fatalf("shared cycle repeated work: fetches=%d credential checks=%d events=%v", fetches.Load(), checks.Load(), events.events)
		}
	})
}

func TestRefresh_SingleRepoAndFetchAllShareTransfer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 1)
		defer a.stopRefresh()
		release := make(chan struct{})
		var fetches, repairs atomic.Int32
		a.refreshHooks.heal = func(*config.Config, string, string) heal.Report {
			repairs.Add(1)
			return heal.Report{}
		}
		a.refreshHooks.fetch = func(context.Context, string) (string, error) {
			fetches.Add(1)
			<-release
			return "", nil
		}
		done := make(chan error, 1)
		go func() { done <- a.fetchAllRepos() }()
		synctest.Wait()
		a.FetchRepo("source-a", "org/repo-0")
		synctest.Wait()
		if fetches.Load() != 1 || repairs.Load() != 1 {
			t.Fatalf("same clone ran concurrent maintenance/transfers: fetches=%d repairs=%d", fetches.Load(), repairs.Load())
		}
		close(release)
		synctest.Wait()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if fetches.Load() != 1 || repairs.Load() != 1 {
			t.Fatalf("joining a transfer queued a redundant follow-up: fetches=%d repairs=%d", fetches.Load(), repairs.Load())
		}
	})
}

func TestRefresh_StatusReadersAndInvalidationBurstCoalesce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 1)
		defer a.stopRefresh()
		release := make(chan struct{})
		var checks atomic.Int32
		a.refreshHooks.status = func(*config.Config) []status.RepoStatus {
			if checks.Add(1) == 1 {
				<-release
			}
			return []status.RepoStatus{{Source: "source-a", Repo: "org/repo-0", State: status.Clean}}
		}
		results := make(chan []StatusResult, 20)
		for range 20 {
			go func() { results <- a.GetAllStatus() }()
		}
		synctest.Wait()
		if checks.Load() != 1 {
			t.Fatalf("concurrent readers started %d status sweeps", checks.Load())
		}
		for range 20 {
			a.RefreshStatus()
		}
		synctest.Wait()
		close(release)
		synctest.Wait()
		for range 20 {
			if got := <-results; len(got) != 1 || got[0].State != "clean" {
				t.Fatalf("shared reader received %v", got)
			}
		}
		if checks.Load() != 2 || len(events.named("status:updated")) != 1 {
			t.Fatalf("invalidation burst needs one follow-up: checks=%d events=%v", checks.Load(), events.events)
		}
		if got := a.GetAllStatus(); len(got) != 1 || checks.Load() != 3 {
			t.Fatalf("a later independent read reused completed status: results=%v checks=%d", got, checks.Load())
		}
	})
}

func splitFetchTestFleet(a *App, groupSizes ...int) {
	original := a.cfg.Sources["source-a"]
	a.cfg.Accounts = make(map[string]config.Account, len(groupSizes))
	a.cfg.Sources = make(map[string]config.Source, len(groupSizes))
	a.cfg.SourceOrder = nil
	offset := 0
	for i, size := range groupSizes {
		source := fmt.Sprintf("source-%d", i)
		account := fmt.Sprintf("account-%d", i)
		a.cfg.Accounts[account] = config.Account{DefaultCredentialType: "token", URL: fmt.Sprintf("https://host-%d.invalid", i)}
		order := original.RepoOrder[offset : offset+size]
		repos := make(map[string]config.Repo, size)
		for _, repo := range order {
			repos[repo] = original.Repos[repo]
		}
		a.cfg.Sources[source] = config.Source{Account: account, Repos: repos, RepoOrder: order}
		a.cfg.SourceOrder = append(a.cfg.SourceOrder, source)
		offset += size
	}
}

func TestRefresh_MixedSingleAndFullFetchesRespectGlobalWorkerLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 12)
		defer a.stopRefresh()
		splitFetchTestFleet(a, 2, 2, 2, 2, 2, 2)
		release := make(chan struct{})
		var active, maximum atomic.Int32
		a.refreshHooks.fetch = func(ctx context.Context, _ string) (string, error) {
			n := active.Add(1)
			defer active.Add(-1)
			for old := maximum.Load(); n > old && !maximum.CompareAndSwap(old, n); old = maximum.Load() {
			}
			select {
			case <-release:
				return "", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		for _, repo := range a.cfg.Sources["source-0"].RepoOrder {
			a.FetchRepo("source-0", repo)
		}
		synctest.Wait()
		if got := active.Load(); got != fetchPerHostConcurrency {
			t.Fatalf("individual requests started %d simultaneous transfers, want %d", got, fetchPerHostConcurrency)
		}

		done := make(chan error, 1)
		go func() { done <- a.fetchAllRepos() }()
		synctest.Wait()
		if got := active.Load(); got != fetchAllConcurrency {
			t.Fatalf("mixed requests started %d simultaneous transfers, want %d", got, fetchAllConcurrency)
		}
		close(release)
		synctest.Wait()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if active.Load() != 0 || maximum.Load() > fetchAllConcurrency {
			t.Fatalf("transfer limit or cleanup failed: active=%d peak=%d", active.Load(), maximum.Load())
		}
	})
}

func TestRefresh_FetchAllHealthyHostFinishesWhileSlowHostWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 16)
		defer a.stopRefresh()
		splitFetchTestFleet(a, 6, 6, 4)
		second := a.cfg.Accounts["account-1"]
		second.URL = "https://HOST-0.invalid.:8443"
		a.cfg.Accounts["account-1"] = second
		healthyPaths := make(map[string]bool)
		for _, repo := range a.cfg.Sources["source-2"].Repos {
			healthyPaths[repo.CloneFolder] = true
		}

		release := make(chan struct{})
		var slowStarted atomic.Int32
		a.refreshHooks.fetch = func(ctx context.Context, path string) (string, error) {
			if healthyPaths[path] {
				return "", nil
			}
			slowStarted.Add(1)
			select {
			case <-release:
				return "", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}

		done := make(chan error, 1)
		go func() { done <- a.fetchAllRepos() }()
		synctest.Wait()
		if got := slowStarted.Load(); got != fetchPerHostConcurrency {
			t.Fatalf("slow hostname started %d fetches before it was released, want %d", got, fetchPerHostConcurrency)
		}
		var healthyDone int
		for _, event := range events.named("fetch:done") {
			payload := event.args[0].(fetchDoneDTO)
			if payload.Source == "source-2" && payload.Error == "" {
				healthyDone++
			}
		}
		if healthyDone != len(healthyPaths) {
			t.Fatalf("healthy host finished %d/%d fetches while slow host waited", healthyDone, len(healthyPaths))
		}
		if runs := events.named("fetch:alldone"); len(runs) != 0 {
			t.Fatal("bulk fetch reported completion with transfers still queued")
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func TestRefresh_EmptyFleetReturnsJSONArray(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		data, err := json.Marshal(a.GetAllStatus())
		if err != nil || string(data) != "[]" {
			t.Fatalf("empty status must cross the Wails bridge as an array: %s, %v", data, err)
		}
	})
}

func TestRefresh_TokenRotationDoesNotShareOrPublishOldCredentials(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 0)
		defer a.stopRefresh()
		oldDone, newDone := make(chan struct{}), make(chan struct{})
		var checks atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			if checks.Add(1) == 1 {
				<-oldDone
				return credential.StatusResult{Primary: credential.StatusError, PAT: credential.StatusError, Overall: credential.StatusError, PrimaryDetail: "old token rejected"}
			}
			<-newDone
			return refreshCredentialOK()
		}
		bulkDone := make(chan struct{})
		go func() {
			a.verifyRefreshCredentials(a.snapshotRefreshConfig())
			close(bulkDone)
		}()
		synctest.Wait()
		a.invalidateCredential("account-a")
		fresh := make(chan CredentialStatus, 1)
		go func() { fresh <- a.CredentialVerify("account-a") }()
		synctest.Wait()
		if checks.Load() != 2 {
			t.Fatalf("rotated credentials joined old verification: checks=%d", checks.Load())
		}
		close(oldDone)
		synctest.Wait()
		if len(events.named("credentials:updated")) != 0 || checks.Load() != 2 {
			t.Fatalf("old check published stale credentials or failed to join current work: checks=%d events=%v", checks.Load(), events.events)
		}
		close(newDone)
		synctest.Wait()
		<-bulkDone
		if got := <-fresh; got.Status != "ok" {
			t.Fatalf("fresh check received obsolete status: %+v", got)
		}
		for _, event := range events.named("credentials:updated") {
			if got := event.args[0].(map[string]CredentialStatus)["account-a"]; got.Status != "ok" {
				t.Fatalf("bulk check published obsolete token status: %+v", got)
			}
		}
	})
}

func TestRefresh_ChangedConfigRejectsOldStatusBeforePublishing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 1)
		defer a.stopRefresh()
		release := make(chan struct{})
		var checks atomic.Int32
		a.refreshHooks.status = func(cfg *config.Config) []status.RepoStatus {
			if checks.Add(1) == 1 {
				<-release
			}
			state := status.Dirty
			if cfg.Sources["source-a"].Repos["org/repo-0"].Name == "new identity" {
				state = status.Clean
			}
			return []status.RepoStatus{{Source: "source-a", Repo: "org/repo-0", State: state}}
		}
		a.RefreshStatus()
		synctest.Wait()
		a.mu.Lock()
		src := a.cfg.Sources["source-a"]
		repo := src.Repos["org/repo-0"]
		repo.Name = "new identity"
		src.Repos["org/repo-0"] = repo
		a.mu.Unlock()
		close(release)
		synctest.Wait()
		published := events.named("status:updated")
		if checks.Load() != 2 || len(published) != 1 {
			t.Fatalf("config mutation published stale work: checks=%d events=%v", checks.Load(), published)
		}
		if got := published[0].args[0].([]StatusResult); len(got) != 1 || got[0].State != "clean" {
			t.Fatalf("published status from an obsolete config: %v", got)
		}
	})
}

func TestRefresh_LocalStatusPrecedesRemoteChecksAndCompletionWaitsForBoth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 1)
		defer a.stopRefresh()
		a.cfg.Accounts["account-b"] = config.Account{DefaultCredentialType: "token"}
		providerDone := make(chan struct{})
		a.probeFlight = &upstreamProbeFlight{done: providerDone}
		credentialsDone := make(chan struct{})
		var mu sync.Mutex
		checks := make(map[string]int)
		a.refreshHooks.credential = func(_ context.Context, _ config.Account, key string, _ *config.Config) credential.StatusResult {
			mu.Lock()
			checks[key]++
			mu.Unlock()
			<-credentialsDone
			return refreshCredentialOK()
		}
		done := make(chan error, 1)
		go func() { done <- a.fetchAllRepos() }()
		synctest.Wait()
		if len(events.named("status:updated")) != 1 || len(events.named("fetch:alldone")) != 0 || len(events.named("credentials:updated")) != 0 {
			t.Fatalf("slow remote checks blocked local status or finished early: %v", events.events)
		}
		close(credentialsDone)
		synctest.Wait()
		if len(events.named("credentials:updated")) != 1 || len(events.named("fetch:alldone")) != 0 {
			t.Fatalf("completion did not wait for the active provider probe: %v", events.events)
		}
		close(providerDone)
		synctest.Wait()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if checks["account-a"] != 1 || checks["account-b"] != 1 || len(events.named("fetch:alldone")) != 1 {
			t.Fatalf("wrong cycle completion/check counts: checks=%v events=%v", checks, events.events)
		}
	})
}

func TestRefresh_ShutdownCancelsWorkersAndRejectsNewWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 1)
		var active atomic.Int32
		a.refreshHooks.fetch = func(ctx context.Context, _ string) (string, error) {
			active.Add(1)
			defer active.Add(-1)
			<-ctx.Done()
			return "", ctx.Err()
		}
		a.refreshHooks.credential = func(ctx context.Context, _ config.Account, _ string, _ *config.Config) credential.StatusResult {
			active.Add(1)
			defer active.Add(-1)
			<-ctx.Done()
			return credential.StatusResult{Overall: credential.StatusOffline}
		}
		done := make(chan error, 1)
		go func() { done <- a.fetchAllRepos() }()
		synctest.Wait()
		if active.Load() != 2 {
			t.Fatalf("test did not reach both blocked workers: %d", active.Load())
		}
		a.stopRefresh()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("shutdown fetch returned %v", err)
		}
		if active.Load() != 0 || a.fetchRun != nil || len(a.repoFetches) != 0 || len(a.credentialRuns) != 0 {
			t.Fatal("shutdown returned while refresh workers were still active")
		}
		if err := a.fetchAllRepos(); !errors.Is(err, context.Canceled) {
			t.Fatalf("fetch after shutdown returned %v", err)
		}
		a.FetchRepo("source-a", "org/repo-0")
		if got := a.GetAllStatus(); len(got) != 0 {
			t.Fatalf("status after shutdown returned %v", got)
		}
	})
}

func TestRefresh_MaintenanceFailureSkipsNetworkAndSurfacesError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 1)
		defer a.stopRefresh()
		var transfers atomic.Int32
		a.refreshHooks.heal = func(*config.Config, string, string) heal.Report {
			return heal.Report{Warnings: []string{"credential isolation repair failed"}}
		}
		a.refreshHooks.fetch = func(context.Context, string) (string, error) {
			transfers.Add(1)
			return "", nil
		}
		err := a.fetchAllRepos()
		if err == nil || !strings.Contains(err.Error(), "credential isolation repair failed") || transfers.Load() != 0 {
			t.Fatalf("unsafe maintenance allowed network work or lost its error: transfers=%d err=%v", transfers.Load(), err)
		}
		perRepo, allDone := events.named("fetch:done"), events.named("fetch:alldone")
		if len(perRepo) != 1 || len(allDone) != 1 {
			t.Fatalf("missing or repeated failure completion events: %v", events.events)
		}
		if perRepo[0].args[0].(fetchDoneDTO).Error == "" || allDone[0].args[0].(fetchAllDoneDTO).Error == "" {
			t.Fatal("completion events hid the maintenance error")
		}
	})
}

func TestRefresh_CredentialVerificationSharesOnlyActiveWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		release := make(chan struct{})
		var checks atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			call := checks.Add(1)
			<-release
			if call == 1 {
				return refreshCredentialOK()
			}
			return credential.StatusResult{Overall: credential.StatusWarning, Primary: credential.StatusWarning}
		}
		results := make(chan CredentialStatus, 20)
		for range 20 {
			go func() { results <- a.CredentialVerify("account-a") }()
		}
		synctest.Wait()
		if checks.Load() != 1 {
			t.Fatalf("concurrent credential checks spawned %d checks", checks.Load())
		}
		close(release)
		synctest.Wait()
		for range 20 {
			if got := <-results; got.Status != "ok" {
				t.Fatalf("shared credential check returned %+v", got)
			}
		}
		if got := a.CredentialVerify("account-a"); got.Status != "warning" || checks.Load() != 2 {
			t.Fatalf("explicit recheck reused a completed result: status=%+v checks=%d", got, checks.Load())
		}
	})
}

func TestRefresh_ShutdownJoinsStandaloneCredentialVerification(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		drain := make(chan struct{})
		cancelled := make(chan struct{})
		a.refreshHooks.credential = func(ctx context.Context, _ config.Account, _ string, _ *config.Config) credential.StatusResult {
			<-ctx.Done()
			close(cancelled)
			<-drain
			return credential.StatusResult{Overall: credential.StatusOffline}
		}
		checked := make(chan CredentialStatus, 1)
		go func() { checked <- a.CredentialVerify("account-a") }()
		synctest.Wait()
		stopped := make(chan struct{})
		go func() {
			a.stopRefresh()
			close(stopped)
		}()
		synctest.Wait()
		select {
		case <-cancelled:
		default:
			t.Fatal("shutdown did not cancel the standalone credential check")
		}
		premature := false
		select {
		case <-stopped:
			premature = true
		default:
		}
		close(drain)
		synctest.Wait()
		<-stopped
		<-checked
		if premature {
			t.Fatal("shutdown returned before the standalone credential worker exited")
		}
	})
}

func TestRefresh_RetriesAConnectRefusedRightAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 1)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.fetch = func(context.Context, string) (string, error) {
			if calls.Add(1) == 1 {
				return "", errors.New("git fetch: exit status 128: fatal: unable to access 'https://h.lan/a.git/': Failed to connect to h.lan port 443 after 5 ms: Couldn't connect to server")
			}
			return "", nil
		}
		if err := a.fetchAllRepos(); err != nil {
			t.Fatalf("FetchAllRepos() = %v, want the retry to succeed", err)
		}
		if calls.Load() != 2 {
			t.Fatalf("fetch calls = %d, want 2 (one retry)", calls.Load())
		}
		done := events.named("fetch:done")
		if len(done) != 1 || done[0].args[0].(fetchDoneDTO).Error != "" {
			t.Fatalf("want one clean fetch:done, got %v", done)
		}
	})
}

func TestRefresh_DoesNotRetryOtherFetchErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 1)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.fetch = func(context.Context, string) (string, error) {
			calls.Add(1)
			return "", errors.New("git fetch: exit status 128: fatal: Authentication failed")
		}
		if err := a.fetchAllRepos(); err == nil {
			t.Fatal("FetchAllRepos() = nil, want the authentication error")
		}
		if calls.Load() != 1 {
			t.Fatalf("fetch calls = %d, want 1 (no retry)", calls.Load())
		}
	})
}

func TestCredentialVerify_RetriesAnOfflineCheckRefusedRightAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			if calls.Add(1) == 1 {
				return credential.StatusResult{Primary: credential.StatusOffline, PAT: credential.StatusOffline, Overall: credential.StatusOffline}
			}
			return refreshCredentialOK()
		}
		if got := a.CredentialVerify("account-a"); got.Status != "ok" || calls.Load() != 2 {
			t.Fatalf("CredentialVerify() = %q after %d checks, want ok after a retry", got.Status, calls.Load())
		}
	})
}

func TestCredentialVerify_DoesNotRetryAnOfflineCheckThatTimedOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			calls.Add(1)
			time.Sleep(15 * time.Second) // a timeout, past the retry budget
			return credential.StatusResult{Primary: credential.StatusOffline, PAT: credential.StatusOffline, Overall: credential.StatusOffline}
		}
		if got := a.CredentialVerify("account-a"); got.Status != "offline" || calls.Load() != 1 {
			t.Fatalf("CredentialVerify() = %q after %d checks, want offline with no retry", got.Status, calls.Load())
		}
	})
}

func TestCredentialVerify_BacksOffOnAPersistentNetworkFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			calls.Add(1)
			return credential.StatusResult{Primary: credential.StatusOffline, PAT: credential.StatusOffline, Overall: credential.StatusOffline}
		}
		started := time.Now()
		if got := a.CredentialVerify("account-a"); got.Status != "offline" {
			t.Fatalf("CredentialVerify() = %q, want offline", got.Status)
		}
		if want := int32(1 + len(retryDelays)); calls.Load() != want {
			t.Fatalf("checks = %d, want %d (one per backoff step)", calls.Load(), want)
		}
		if elapsed := time.Since(started); elapsed != 4600*time.Millisecond {
			t.Fatalf("backoff took %v, want 4.6s (100ms + 500ms + 1s + 3s)", elapsed)
		}
	})
}

func TestCredentialVerify_DoesNotRetryAnAuthenticationError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 0)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
			calls.Add(1)
			return credential.StatusResult{Primary: credential.StatusError, PAT: credential.StatusError, Overall: credential.StatusError, PrimaryFailure: &provider.ProviderError{Class: provider.ClassUnauthorized, Detail: "HTTP 401"}}
		}
		if got := a.CredentialVerify("account-a"); got.Status != "error" || calls.Load() != 1 || got.Problem == nil || got.Problem.Code != "provider.unauthorized" {
			t.Fatalf("CredentialVerify() = %q after %d checks, want error with no retry", got.Status, calls.Load())
		}
	})
}

func TestRefresh_BacksOffOnAPersistentRefusal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := refreshTestApp(t, 1)
		defer a.stopRefresh()
		var calls atomic.Int32
		a.refreshHooks.fetch = func(context.Context, string) (string, error) {
			calls.Add(1)
			return "", errors.New("fatal: unable to access 'https://h.lan/a.git/': Failed to connect to h.lan port 443 after 3 ms: Couldn't connect to server")
		}
		if err := a.fetchAllRepos(); err == nil {
			t.Fatal("FetchAllRepos() = nil, want the refusal to surface after the retries")
		}
		if want := int32(1 + len(retryDelays)); calls.Load() != want {
			t.Fatalf("fetch calls = %d, want %d", calls.Load(), want)
		}
	})
}

func TestCredentialVerify_ExposesTokenExpiry(t *testing.T) {
	a, _ := refreshTestApp(t, 0)
	defer a.stopRefresh()
	expiry := time.Date(2026, 11, 1, 12, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
		r := refreshCredentialOK()
		r.ExpiresAt = expiry
		return r
	}
	if got := a.CredentialVerify("account-a"); got.ExpiresAt != "2026-11-01T10:00:00Z" {
		t.Fatalf("ExpiresAt = %q, want the UTC RFC 3339 time", got.ExpiresAt)
	}

	a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
		return refreshCredentialOK()
	}
	a.invalidateCredential("account-a")
	raw, err := json.Marshal(a.CredentialVerify("account-a"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "expiresAt") {
		t.Fatalf("unknown expiry reached the frontend: %s", raw)
	}
}

func TestRefresh_StartupStreamSupersedesOlderPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, events := refreshTestApp(t, 20)
		defer a.stopRefresh()
		original := a.refreshHooks.status
		release := make(chan struct{})
		a.refreshHooks.status = func(cfg *config.Config) []status.RepoStatus {
			<-release
			return original(cfg)
		}
		if err := a.BeginStatus(1); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		a.mu.Lock()
		a.configRevision++
		delete(a.cfg.Sources["source-a"].Repos, "org/repo-0")
		a.mu.Unlock()
		if err := a.BeginStatus(2); err != nil {
			t.Fatal(err)
		}
		close(release)
		synctest.Wait()
		messages := events.named("status:batch")
		seen := map[string]bool{}
		for i, m := range messages {
			b := m.args[0].(StatusBatch)
			if b.PassID != 2 || b.Revision != 1 || b.Done != (i == len(messages)-1) || len(b.Items) > 8 {
				t.Fatalf("unexpected batch %d: %+v", i, b)
			}
			for _, r := range b.Items {
				seen[r.Repo] = true
			}
		}
		if len(messages) != 4 || len(seen) != 19 || seen["org/repo-0"] {
			t.Fatalf("events=%d repos=%v", len(messages), seen)
		}
	})
}

func TestHealGate(t *testing.T) {
	t.Run("fetch and pull share the clone gate", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a, events := refreshTestApp(t, 2)
			const source, first, second = "source-a", "org/repo-0", "org/repo-1"
			release := make(chan struct{})
			var calls atomic.Int32
			a.refreshHooks.heal = func(_ *config.Config, _, repo string) heal.Report {
				if repo == first {
					calls.Add(1)
					<-release
				}
				return heal.Report{}
			}
			a.refreshHooks.pull = func(context.Context, string) error { return nil }
			a.FetchRepo(source, first)
			synctest.Wait()
			a.PullRepo(source, first)
			synctest.Wait() // The queued pull must not consume the last host slot.
			a.PullRepo(source, second)
			synctest.Wait()
			active := calls.Load()
			completed := events.named("pull:done")
			close(release)
			synctest.Wait()
			a.stopRefresh()
			if active != 1 || len(completed) != 1 || completed[0].args[0].(pullDoneDTO).Repo != second {
				t.Fatalf("while fetching first clone: entered %d, completed %+v", active, completed)
			}
			if calls.Load() != 2 || len(events.named("pull:done")) != 2 || len(events.named("fetch:done")) != 1 || len(a.repairPaths.entries) != 0 {
				t.Fatal("repairs did not finish once each and release their gates")
			}
		})
	})
	t.Run("directory aliases share one queue", func(t *testing.T) {
		root := t.TempDir()
		clone := filepath.Join(root, "clone")
		if err := os.Mkdir(clone, 0700); err != nil {
			t.Fatal(err)
		}
		alias := filepath.Join(root, "alias")
		if err := os.Symlink(clone, alias); err != nil {
			t.Skipf("directory symlink unavailable: %v", err)
		}
		synctest.Test(t, func(t *testing.T) {
			var gate pathGate
			release := gate.lock(clone)
			entered := make(chan struct{})
			go func() {
				unlock := gate.lock(alias)
				close(entered)
				unlock()
			}()
			synctest.Wait()
			select {
			case <-entered:
				t.Error("alias entered before the first repair finished")
			default:
			}
			release()
			<-entered
		})
	})
	t.Run("queued repair rechecks account ownership", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			a, _ := refreshTestApp(t, 1)
			const source, repo = "source-a", "org/repo-0"
			cfg := a.snapshotRefreshConfig()
			path := status.RepoPath(cfg, source, repo, cfg.Sources[source].Repos[repo])
			release := a.repairPaths.lock(path)
			a.refreshHooks.heal = func(*config.Config, string, string) heal.Report {
				t.Error("old account repaired the clone")
				return heal.Report{}
			}
			done := make(chan bool, 1)
			go func() {
				_, current := a.repairClone(cfg, source, repo)
				done <- current
			}()
			synctest.Wait()
			a.mu.Lock()
			s := a.cfg.Sources[source]
			s.Account = "new-owner"
			a.cfg.Sources[source] = s
			a.mu.Unlock()
			release()
			if <-done {
				t.Fatal("expected a stale repair after the clone changed hands")
			}
		})
	})
	t.Run("account reconfiguration releases the config lock", func(t *testing.T) {
		a, cfgPath := newWorkspaceTestApp(t)
		a.refreshHooks = &refreshHooks{}
		var calls int
		a.refreshHooks.heal = func(cfg *config.Config, source, repo string) heal.Report {
			calls++
			if cfg == a.cfg || cfg.Accounts["github-alice"].Name != "Updated" {
				t.Fatal("repair did not receive a snapshot of the saved account")
			}
			if !a.mu.TryLock() {
				t.Fatal("account reconfiguration held the config lock across git")
			}
			a.mu.Unlock()
			if a.maintenanceMu.TryRLock() {
				a.maintenanceMu.RUnlock()
				t.Fatal("clone repairs may race this account change")
			}
			return heal.Report{Fixed: []string{"set identity"}}
		}
		err := a.UpdateAccount(UpdateAccountRequest{Key: "github-alice", URL: "https://github.com", Username: "alice", Name: "Updated", Email: "alice@example.invalid"})
		if err != nil || calls != 2 {
			t.Fatalf("update repaired %d entries, err %v", calls, err)
		}
		if got := loadConfig(t, cfgPath).Accounts["github-alice"].Name; got != "Updated" {
			t.Fatalf("saved account name = %q", got)
		}
	})
}
