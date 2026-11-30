package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/diag"
	"github.com/LuisPalacios/gitbox/pkg/freshness"
	"github.com/LuisPalacios/gitbox/pkg/freshness/probe"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/heal"
	"github.com/LuisPalacios/gitbox/pkg/pathkey"
	"github.com/LuisPalacios/gitbox/pkg/status"
)

type statusFlight struct {
	stream  uint64
	done    chan struct{}
	results []StatusResult
	emit    bool
	dirty   bool
}
type fetchFlight struct {
	done chan struct{}
	err  error
}
type repoFetchFlight struct {
	done         chan struct{}
	cfg          *config.Config
	source, repo string
	// background is set on a fetch of the idle sweep, whose events the
	// window does not count in a run (#436).
	background bool
	err        error
}
type credentialFlight struct {
	done   chan struct{}
	result CredentialStatus
}

// I inject work at the app boundary so concurrency tests need no Wails runtime.
type refreshHooks struct {
	status     func(*config.Config) []status.RepoStatus
	fetch      func(context.Context, string) (string, error)
	heal       func(*config.Config, string, string) heal.Report
	credential func(context.Context, config.Account, string, *config.Config) credential.StatusResult
	pull       func(ctx context.Context, repoPath string) error
	pullCheck  func(context.Context, string) (git.PullSkipReason, git.RepoStatus, error)
	// dial replaces the connect that decides whether a server is reachable.
	// With hooks set and dial nil, every server counts as reachable.
	dial func(ctx context.Context, addr string) error
	// local replaces probe.ReadClone, heads probe.New (the quick check's
	// remote answers, which must run their queries through the limiter) and
	// token the API token resolution. With hooks set and local nil, no
	// clone's refs can be read, so every clone fetches.
	local func(ctx context.Context, path string) (freshness.Local, time.Time)
	heads func(accounts map[string]probe.Account, limiter probe.Limiter) freshness.Sources
	token func(ctx context.Context, account string) (string, error)
	// planned sees every job submitted to the fetch planner.
	planned func(ref repoRef, priority int)
	// sweepRead replaces what the idle sweep reads of a clone on disk: its
	// last fetch time and whether it holds a git lock (#436).
	sweepRead func(path string) (lastFetch time.Time, locked bool)
}

// I detach only the inputs refresh workers read, preserving configured order.
func (s *localSession) snapshotRefreshConfig() *config.Config {
	cfg, _ := s.refreshSnapshot()
	return cfg
}

func (s *localSession) refreshSnapshot() (*config.Config, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refreshConfigLocked(), s.configRevision
}

func (s *localSession) refreshConfigLocked() *config.Config {
	c := s.cfg
	if c == nil {
		return &config.Config{Accounts: map[string]config.Account{}, Sources: map[string]config.Source{}}
	}
	out := &config.Config{Global: config.GlobalConfig{Roots: append([]string(nil), c.Global.Roots...)}, Accounts: make(map[string]config.Account, len(c.Accounts)), Sources: make(map[string]config.Source, len(c.Sources)), SourceOrder: append([]string(nil), c.OrderedSourceKeys()...)}
	if c.Global.CredentialSSH != nil {
		v := *c.Global.CredentialSSH
		out.Global.CredentialSSH = &v
	}
	if c.Global.CredentialGCM != nil {
		v := *c.Global.CredentialGCM
		out.Global.CredentialGCM = &v
	}
	if c.Global.CredentialToken != nil {
		v := *c.Global.CredentialToken
		out.Global.CredentialToken = &v
	}
	if len(c.SourceOrder) == 0 {
		sort.Strings(out.SourceOrder)
	}
	for key, acct := range c.Accounts {
		if acct.SSH != nil {
			v := *acct.SSH
			acct.SSH = &v
		}
		if acct.GCM != nil {
			v := *acct.GCM
			acct.GCM = &v
		}
		out.Accounts[key] = acct
	}
	for key, src := range c.Sources {
		dst := config.Source{Account: src.Account, Folder: src.Folder, Root: src.Root, Repos: make(map[string]config.Repo, len(src.Repos)), RepoOrder: append([]string(nil), src.OrderedRepoKeys()...)}
		if len(src.RepoOrder) == 0 {
			sort.Strings(dst.RepoOrder)
		}
		maps.Copy(dst.Repos, src.Repos)
		out.Sources[key] = dst
	}
	return out
}

func (s *localSession) refreshContextLocked() context.Context {
	if s.refreshCtx == nil {
		s.refreshCtx, s.refreshCancel = context.WithCancel(context.Background())
	}
	return s.refreshCtx
}
func (s *localSession) refreshContext() context.Context {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	return s.refreshContextLocked()
}

// startRefresh opens a refresh run after stopRefresh closed the last one
// (#373); on a session that never closed it does nothing. It first waits
// for every worker of the closed run to return, however long that takes,
// so no goroutine of that run outlives it and every flight it left is
// finished. The new run gets a fresh context, and drops what the closed one
// learnt while it was cancelled: the status cache of its last sweep and
// the servers it found down, whose watcher is gone.
func (s *localSession) startRefresh() {
	s.refreshMu.Lock()
	drained := s.refreshDrained
	s.refreshMu.Unlock()
	if drained != nil {
		<-drained
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if !s.refreshClosed {
		return
	}
	s.refreshClosed, s.refreshDrained = false, nil
	s.refreshCtx, s.refreshCancel = context.WithCancel(context.Background())
	s.cachedStatus, s.cachedStatusConfig = nil, nil
	s.forgetNetworkDown()
}

// stopRefresh closes the refresh run: it cancels every piece of work in
// flight and waits for it to stop, for shutdownWait at most. The cancel
// already reached the git processes and what they started, so a worker
// still running after that is stuck outside git, and closing the app does
// not wait for it; startRefresh does.
func (s *localSession) stopRefresh() {
	s.refreshMu.Lock()
	if !s.refreshClosed {
		s.refreshClosed = true
		s.refreshContextLocked()
		s.refreshCancel()
		drained := make(chan struct{})
		s.refreshDrained = drained
		go func() {
			s.refreshWG.Wait()
			close(drained)
		}()
	}
	drained := s.refreshDrained
	s.refreshMu.Unlock()
	if drained == nil {
		return // closed with nothing started
	}
	select {
	case <-drained:
	case <-time.After(shutdownWait):
	}
}

// goTracked runs work as part of what stopRefresh waits for. It reports
// false, without running it, while the refresh run is closed.
func (s *localSession) goTracked(work func()) bool {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshClosed {
		return false
	}
	s.refreshWG.Go(work)
	return true
}

// healRepo repairs a clone's configuration before network work. Its reads
// are bounded and stop when the app closes.
func (s *localSession) healRepo(cfg *config.Config, source, repo string) heal.Report {
	return s.healRepoContext(s.refreshContext(), cfg, source, repo)
}

func (s *localSession) healRepoContext(ctx context.Context, cfg *config.Config, source, repo string) heal.Report {
	if s.refreshHooks != nil && s.refreshHooks.heal != nil {
		return s.refreshHooks.heal(cfg, source, repo)
	}
	if s.shell.isReadOnly() {
		return heal.Report{} // the clone stays as it is
	}
	ctx, cancel := context.WithTimeout(ctx, healReadTimeout)
	defer cancel()
	return heal.RepoContext(ctx, cfg, source, repo)
}
func (s *localSession) overlayStatus(local []StatusResult) []StatusResult {
	out := make([]StatusResult, len(local))
	copy(out, local)
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, check := range s.statusNetwork {
		if live, ok := statusRepoIdentity(s.cfg, key); !ok || live != check.identity {
			delete(s.statusNetwork, key)
		}
	}
	for key, identity := range s.pullRepairs {
		if live, ok := statusRepoIdentity(s.cfg, key); !ok || live != identity {
			delete(s.pullRepairs, key)
		}
	}
	for i := range out {
		row := &out[i]
		if s.upstreamGone[row.Source+"/"+row.Repo] {
			row.State = status.UpstreamGone.String()
		}
		row.CheckedAt = s.networkCheckedAt(*row)
	}
	return out
}

func (s *localSession) requestStatus(emit, dirty bool) *statusFlight {
	return s.requestStatusStream(emit, dirty, 0)
}

func (s *localSession) requestStatusStream(publishFinal, dirty bool, stream uint64) *statusFlight {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshClosed {
		done := make(chan struct{})
		close(done)
		return &statusFlight{done: done}
	}
	if call := s.statusRun; call != nil {
		if stream != 0 {
			call.stream = stream
			call.dirty = true
		}
		call.emit = call.emit || publishFinal
		call.dirty = call.dirty || dirty
		return call
	}
	call := &statusFlight{done: make(chan struct{}), emit: publishFinal, stream: stream}
	s.statusRun = call
	s.refreshWG.Go(func() {
		for {
			s.refreshMu.Lock()
			call.dirty = false
			pass := call.stream
			s.refreshMu.Unlock()
			cfg, revision := s.refreshSnapshot()
			op := s.shell.newOperation().atRevision(revision)
			sweepStarted := time.Now()
			convert := func(raw []status.RepoStatus) []StatusResult {
				rows := make([]StatusResult, len(raw))
				for i, r := range raw {
					rows[i] = toStatusResult(r)
					rows[i].sweepStarted = sweepStarted
				}
				return rows
			}
			var publish func([]status.RepoStatus)
			if pass != 0 {
				publish = func(raw []status.RepoStatus) {
					s.refreshMu.Lock()
					defer s.refreshMu.Unlock()
					if !s.refreshClosed && !call.dirty && call.stream == pass {
						emit(op, "status:batch", StatusBatch{PassID: pass, Revision: revision, Items: s.overlayStatus(convert(raw))})
					}
				}
			}
			var raw []status.RepoStatus
			var err error
			if s.refreshHooks != nil && s.refreshHooks.status != nil {
				raw = s.refreshHooks.status(cfg)
				if publish != nil {
					for i := 0; i < len(raw); i += 8 {
						publish(raw[i:min(i+8, len(raw))])
					}
				}
			} else {
				raw, err = status.CheckAllBatches(s.refreshContext(), cfg, statusTimeout, publish)
			}
			s.shell.recordActivity(diag.Status, sweepStarted, time.Now(), nil, "", err)
			local := convert(raw)
			current, currentRevision := s.refreshSnapshot()
			s.refreshMu.Lock()
			if !s.refreshClosed && (call.dirty || revision != currentRevision || !reflect.DeepEqual(cfg, current)) {
				s.refreshMu.Unlock()
				continue
			}
			s.cachedStatus = local
			s.cachedStatusConfig = cfg
			s.dropResumeRows()
			call.results = local
			if call.emit && !s.refreshClosed {
				emit(op, "status:updated", s.overlayStatus(local))
			}
			if pass != 0 && !s.refreshClosed {
				emit(op, "status:batch", StatusBatch{PassID: pass, Revision: revision, Done: true})
			}
			s.statusRun = nil
			close(call.done)
			s.refreshMu.Unlock()
			return
		}
	})
	return call
}

// StatusBatch belongs to one renderer request and one observed configuration.
type StatusBatch struct {
	PassID   uint64         `json:"passID"`
	Revision uint64         `json:"revision"`
	Items    []StatusResult `json:"items"`
	Done     bool           `json:"done"`
}

// BeginStatus starts a shared local sweep without waiting for every clone.
func (a *sessionAPI) BeginStatus(passID uint64) error { return a.be().BeginStatus(passID) }

// GetAllStatus shares an active local sweep; a later independent request stays fresh.
func (a *sessionAPI) GetAllStatus() []StatusResult { return a.be().GetAllStatus() }

// getAllStatusLocal is the local backend's GetAllStatus.
func (s *localSession) getAllStatusLocal() []StatusResult {
	call := s.requestStatus(false, false)
	<-call.done
	return s.overlayStatus(call.results)
}

// RefreshStatus retains at most one pending invalidation while local work runs.
func (a *sessionAPI) RefreshStatus() { a.be().RefreshStatus() }

// refreshStatusLocal is the local backend's RefreshStatus.
func (s *localSession) refreshStatusLocal() {
	s.requestStatus(true, true)
	s.probeUpstreamExistenceAsync()
}

// I overlay provider results without spawning another fleet of git processes.
func (s *localSession) emitCachedStatus() {
	current, revision := s.refreshSnapshot()
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.cachedStatusConfig != nil && reflect.DeepEqual(current, s.cachedStatusConfig) && !s.refreshClosed {
		emit(s.shell.newOperation().atRevision(revision), "status:updated", s.overlayStatus(s.cachedStatus))
	}
}

func (s *localSession) sameRefreshRepo(cfg *config.Config, source, repo string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sameRefreshRepoLocked(cfg, source, repo)
}

func (s *localSession) sameRefreshRepoLocked(cfg *config.Config, source, repo string) bool {
	current := s.cfg
	if current == nil {
		return false
	}
	src, ok := cfg.Sources[source]
	n, exists := current.Sources[source]
	if !ok || !exists || src.Account != n.Account || src.Folder != n.Folder || src.Root != n.Root {
		return false
	}
	old, ok := src.Repos[repo]
	now, exists := n.Repos[repo]
	account, hadAccount := cfg.Accounts[src.Account]
	live, hasAccount := current.Accounts[n.Account]
	return ok && exists && old == now && hadAccount && hasAccount && reflect.DeepEqual(account, live) &&
		slices.Equal(cfg.Global.Roots, current.Global.Roots) &&
		reflect.DeepEqual(cfg.Global.CredentialGCM, current.Global.CredentialGCM) &&
		reflect.DeepEqual(cfg.Global.CredentialSSH, current.Global.CredentialSSH) &&
		reflect.DeepEqual(cfg.Global.CredentialToken, current.Global.CredentialToken)
}

// fetchOne fetches one clone: the one fetch path every trigger reaches
// through the planner. A background fetch, the idle sweep's (#436), marks
// its events so the window shows no spinner and no card for it, while its
// result still updates the clone's row.
func (s *localSession) fetchOne(cfg *config.Config, revision uint64, source, repo string, lost *sync.Map, background bool) error {
	op := s.shell.newOperation().atRevision(revision)
	src, ok := cfg.Sources[source]
	if !ok {
		err := fmt.Errorf("source %q not found", source)
		emit(op, "fetch:done", fetchDoneDTO{fetchEventDTO: fetchEventDTO{Source: source, Repo: repo, Error: userMsg(err), Background: background}})
		return err
	}
	r, ok := src.Repos[repo]
	if !ok {
		err := fmt.Errorf("repo %q not found", repo)
		emit(op, "fetch:done", fetchDoneDTO{fetchEventDTO: fetchEventDTO{Source: source, Repo: repo, Error: userMsg(err), Background: background}})
		return err
	}
	account := cfg.Accounts[src.Account]
	addr := serverAddr(account)
	ctx := s.refreshContext()
	path := status.RepoPath(cfg, source, repo, r)
	key := pathkey.Compare(path)
	for {
		s.refreshMu.Lock()
		if s.refreshClosed {
			s.refreshMu.Unlock()
			return context.Canceled
		}
		if s.repoFetches == nil {
			s.repoFetches = make(map[string]*repoFetchFlight)
		}
		if active := s.repoFetches[key]; active != nil {
			s.refreshMu.Unlock()
			select {
			case <-active.done:
			case <-ctx.Done():
				return ctx.Err()
			}
			if active.source == source && active.repo == repo && reflect.DeepEqual(active.cfg, cfg) {
				if lost != nil && addr != "" && isConnectionFailure(active.err) {
					lost.Store(addr, true)
				}
				if active.background && !background {
					// The flight's events were background ones: a caller
					// the window counts, a Fetch all run, reports the
					// clone's result itself.
					emit(s.currentRepoOperation(op, cfg, source, repo), "fetch:done", fetchDoneDTO{fetchEventDTO: fetchResult(source, repo, addr, active.err)})
				}
				return active.err
			}
			continue
		}
		call := &repoFetchFlight{done: make(chan struct{}), cfg: cfg, source: source, repo: repo, background: background}
		s.repoFetches[key] = call
		s.refreshMu.Unlock()
		var err error
		if lost != nil && fetchEndpointLost(lost, addr) {
			started := time.Now()
			err = skipUnreachable(op, source, repo, addr)
			s.shell.recordActivity(diag.Fetch, started, time.Now(), nil, path, err)
		} else {
			err = s.performFetch(op, cfg, source, repo, path, lost, background)
			if lost != nil && addr != "" && isConnectionFailure(err) {
				lost.Store(addr, true)
			}
		}
		s.refreshMu.Lock()
		call.err = err
		delete(s.repoFetches, key)
		close(call.done)
		s.refreshMu.Unlock()
		return err
	}
}

// retryDelays is the backoff for a network check that couldn't reach its
// server: the quick retries ride out macOS refusing LAN connections right
// after launch, the later ones a short network blip.
var retryDelays = []time.Duration{100 * time.Millisecond, 500 * time.Millisecond, time.Second, 3 * time.Second}

// retryBudget caps how long after the first attempt a check keeps
// retrying. A server that is really down times out after longer than this
// on its own, so it isn't retried at all.
const retryBudget = 10 * time.Second

// retryWithBackoff calls again after each delay in retryDelays while again
// reports a failure worth retrying, the run is not cancelled, and the
// budget since started isn't spent.
func retryWithBackoff(ctx context.Context, started time.Time, again func() bool) {
	for _, d := range retryDelays {
		if time.Since(started) > retryBudget {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(d):
		}
		if !again() {
			return
		}
	}
}

func (s *localSession) performFetch(op eventOperation, cfg *config.Config, source, repo, path string, lost *sync.Map, background bool) (err error) {
	started := time.Now()
	var queueDepth *int
	defer func() { s.shell.recordActivity(diag.Fetch, started, time.Now(), queueDepth, path, err) }()
	ctx := s.refreshContext()
	report, unlock, err := s.prepareClone(ctx, cfg, repoRef{source, repo}, path, func() {
		emit(op, "fetch:start", fetchEventDTO{Source: source, Repo: repo, Background: background})
	}, nil)
	if err != nil {
		emit(op, "fetch:done", fetchDoneDTO{fetchEventDTO: fetchEventDTO{Source: source, Repo: repo, Error: userMsg(err), Background: background}})
		return err
	}
	defer unlock()
	account := cfg.Accounts[cfg.Sources[source].Account]
	addr := serverAddr(account)
	if len(report.Trust) > 0 {
		err = report.Trust[0].Err()
	} else if len(report.Warnings) > 0 {
		err = fmt.Errorf("repository maintenance: %s", strings.Join(report.Warnings, "; "))
	} else {
		remote := "origin"
		if cfg.Sources[source].Repos[repo].FetchAllRemotes {
			remote = "--all"
		}
		fetch := func(ctx context.Context, path string) (string, error) {
			return git.FetchCapturedContext(ctx, path, remote)
		}
		if s.refreshHooks != nil && s.refreshHooks.fetch != nil {
			fetch = s.refreshHooks.fetch
		}
		err = s.onServer(addr, func(ctx context.Context) error {
			release, depth, err := s.fetches.acquireFor(ctx, cfg, account)
			queueDepth = &depth
			if err != nil {
				return err
			}
			defer release()
			if lost != nil && fetchEndpointLost(lost, addr) {
				return errServerUnreachable
			}
			if !s.sameRefreshRepo(cfg, source, repo) {
				return errCloneSettingsChanged
			}
			ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
			defer cancel()
			started := time.Now()
			_, err = fetch(ctx, path)
			if git.IsRefusedFast(err) {
				// A connect refused within milliseconds right after launch is
				// usually macOS Local Network privacy still checking the new
				// process; a few quick retries ride it out. A server that is
				// really down times out instead and isn't retried.
				retryWithBackoff(ctx, started, func() bool {
					_, err = fetch(ctx, path)
					return git.IsRefusedFast(err)
				})
			}
			return err
		})
	}
	payload := fetchDoneDTO{fetchEventDTO: fetchResult(source, repo, addr, err)}
	payload.Background = background
	if report.Skipped == "" && !s.shell.isReadOnly() {
		payload.RepairWarnings = append([]string{}, report.OtherWarnings()...)
	}
	if (err == nil || git.IsUpstreamGoneError(err)) && s.sameRefreshRepo(cfg, source, repo) {
		s.recordFetchStatus(cfg, source, repo, err != nil, time.Now())
	}
	emit(s.currentRepoOperation(op, cfg, source, repo), "fetch:done", payload)
	return err
}

// fetchResult is what a fetch:done says of a fetch of source/repo against
// the server at addr that ended with err.
func fetchResult(source, repo, addr string, err error) fetchEventDTO {
	out := fetchEventDTO{Source: source, Repo: repo}
	if errors.Is(err, errServerUnreachable) {
		out.Error, out.Code, out.Host = unreachableDetails(addr)
		out.Skipped = true
	} else if err != nil {
		describeFetchFailure(&out, err)
		out.UpstreamGone = git.IsUpstreamGoneError(err)
	}
	return out
}

// errServerUnreachable is the failure of network work that was not attempted,
// or was stopped, because its server does not answer.
var errServerUnreachable = errors.New("cannot reach the server")

// onServer runs a piece of network work against the server at addr under the
// network guard. The work does not start when the server is unreachable, and
// it is cancelled the moment the server stops answering; either way the
// result is errServerUnreachable. Work that fails for lack of a connection
// makes the guard test the server at once, which stops everything else that
// uses it.
func (s *localSession) onServer(addr string, work func(context.Context) error) error {
	return s.onServerCtx(s.refreshContext(), addr, work)
}

// onServerCtx is onServer for work that parent can also stop, such as a
// pull a remote window asked for: its request ends with the connection.
func (s *localSession) onServerCtx(parent context.Context, addr string, work func(context.Context) error) error {
	ctx, end, ok := s.beginNetworkOp(parent, addr)
	if !ok {
		return errServerUnreachable
	}
	err := work(ctx)
	stopped := ctx.Err() != nil && parent.Err() == nil
	end()
	if err == nil {
		return nil
	}
	if stopped || isConnectionFailure(err) && !s.confirmReachable(parent, addr) {
		return errServerUnreachable
	}
	return err
}

// unreachableDetails reports an operation the network guard stopped or
// skipped because its server did not answer.
func unreachableDetails(addr string) (message, code, host string) {
	host, _, _ = net.SplitHostPort(addr)
	return userMsg(errServerUnreachable), "git." + string(git.CodeOffline), host
}

// skipUnreachable reports a clone as failed without trying it: its server is
// unreachable.
func skipUnreachable(op eventOperation, source, repo, addr string) error {
	payload := fetchDoneDTO{fetchEventDTO: fetchEventDTO{Source: source, Repo: repo}}
	payload.Error, payload.Code, payload.Host = unreachableDetails(addr)
	payload.Skipped = true
	emit(op, "fetch:done", payload)
	return errServerUnreachable
}

// isConnectionFailure reports whether a fetch failed because the server
// could not be reached, as opposed to failing against a server it reached.
func isConnectionFailure(err error) bool {
	ge, ok := errors.AsType[*git.GitError](err)
	return ok && (ge.Code == git.CodeOffline || ge.Code == git.CodeTimeout)
}

// probeServers connects once to the server of every account that has clones,
// all at the same time, so the answer for each is known (and shared by every
// later reachable call) within one connect timeout.
func (s *localSession) probeServers(ctx context.Context, cfg *config.Config) {
	var wg sync.WaitGroup
	seen := make(map[string]bool)
	for _, src := range cfg.Sources {
		addr := serverAddr(cfg.Accounts[src.Account])
		if addr == "" || seen[addr] {
			continue
		}
		seen[addr] = true
		wg.Go(func() { s.reachable(ctx, addr) })
	}
	wg.Wait()
}

// anyServerReachable reports whether at least one account's server answers.
func (s *localSession) anyServerReachable(ctx context.Context, cfg *config.Config) bool {
	for _, acct := range cfg.Accounts {
		if s.reachable(ctx, serverAddr(acct)) {
			return true
		}
	}
	return len(cfg.Accounts) == 0
}

// describeFetchFailure adds what the frontend needs to explain a failed
// fetch: the scrubbed text and, as data, the code, the server that could not
// be reached and whether the connect was refused at once. The frontend
// groups failures by these facts, never by reading the text.
func describeFetchFailure(payload *fetchEventDTO, err error) {
	ue := toUserError(err)
	payload.Error, payload.Code = ue.String(), ue.Code
	if ge, ok := errors.AsType[*git.GitError](err); ok {
		payload.Host = ge.Host
	}
	payload.UnsafeConfig = unsafeConfigOf(err)
	payload.RefusedFast = git.IsRefusedFast(err)
}

// fetchAllStartDTO is the payload of a fetch:allstart that fetches only
// some clones: a quick check that found the rest unchanged (#435). A run
// of every clone sends no payload.
type fetchAllStartDTO struct {
	Partial bool     `json:"partial,omitempty"`
	Repos   []string `json:"repos,omitempty"`
}

// fetchAllReposLocal is the local backend's FetchAllRepos.
func (s *localSession) fetchAllReposLocal() error {
	return s.fetchAllReposContext(s.refreshContext())
}

func (s *localSession) fetchAllReposContext(ctx context.Context) error {
	s.refreshMu.Lock()
	if s.refreshClosed {
		s.refreshMu.Unlock()
		return context.Canceled
	}
	if active := s.fetchRun; active != nil {
		s.refreshMu.Unlock()
		select {
		case <-active.done:
			return active.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	call := &fetchFlight{done: make(chan struct{})}
	s.fetchRun = call
	s.refreshWG.Go(func() {
		op := s.shell.newOperation()
		err := s.fetchCycle(func(start fetchAllStartDTO) {
			if start.Partial {
				emit(op, "fetch:allstart", start)
			} else {
				emit(op, "fetch:allstart", any(nil)) // every clone, as a window of any build reads it
			}
		})
		payload := fetchAllDoneDTO{}
		if err != nil {
			payload.Error = userMsg(err)
		}
		emit(op.currentRevision(), "fetch:alldone", payload)
		s.refreshMu.Lock()
		call.err = err
		s.fetchRun = nil
		close(call.done)
		s.refreshMu.Unlock()
	})
	s.refreshMu.Unlock()
	select {
	case <-call.done:
		return call.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// fetchCycle runs the quick check and fetches what it decided, through the
// planner, and checks the servers, the credentials and whether each
// upstream still exists. It calls started once, before any fetch, with the
// clones it fetches when that is not every clone.
func (s *localSession) fetchCycle(started func(fetchAllStartDTO)) (err error) {
	begun := time.Now()
	defer func() { s.shell.recordActivity(diag.FetchAll, begun, time.Now(), nil, "", err) }()
	var errs []error
	// announced holds the clones the run's fetch:allstart named, the
	// fetched ones of a partial run or every clone of pass 0's config. The
	// window builds the run from that event alone, so the second pass,
	// after a config change, fetches only clones it named; anything else
	// waits for the next cycle.
	var announced map[string]bool
	for pass := range 2 {
		cfg, revision := s.refreshSnapshot()
		clones := configuredClones(cfg)
		// One short connect per server decides, before anything is queued,
		// which servers are there. Nothing goes out to one that is not.
		ctx := s.refreshContext()
		wasDown := s.forgetNetworkDown()
		s.probeServers(ctx, cfg)
		if wasDown && len(s.downServers()) == 0 {
			s.publishNetworkState() // the network is back
		}
		reachable := s.anyServerReachable(ctx, cfg)
		round := &fetchRound{cfg: cfg, revision: revision}
		decisions := s.quickCheck(ctx, round, clones)
		var jobs []*fetchJob
		fetched := make([]string, 0, len(clones))
		for i, d := range decisions {
			if d.Reason.Fetch() && (announced == nil || announced[d.ID]) {
				jobs = append(jobs, s.roundJob(round, clones[i], d.Reason.Priority()))
				fetched = append(fetched, d.ID)
			}
		}
		if pass == 0 {
			start := fetchAllStartDTO{}
			announced = make(map[string]bool, len(clones))
			if len(jobs) < len(clones) {
				start.Partial, start.Repos = true, fetched
				for _, id := range fetched {
					announced[id] = true
				}
			} else {
				for _, ref := range clones {
					announced[cloneID(ref)] = true
				}
			}
			started(start)
		}
		// The remote checks run beside the fetches: the credentials, and,
		// after the quick check settled what origin answered, existence.
		var network sync.WaitGroup
		if s.credentialSweepDue() {
			network.Go(func() { s.verifyRefreshCredentials(cfg) })
		}
		if reachable {
			network.Go(func() { s.probeUpstreamExistenceSince(begun) })
		}
		s.submitFetches(cfg, jobs)
		round.wg.Wait()
		errs = round.errs
		// I publish local changes before waiting for remote checks.
		local := s.requestStatus(true, reachable)
		<-local.done
		network.Wait()
		s.emitCachedStatus()
		if s.refreshContext().Err() != nil {
			return s.refreshContext().Err()
		}
		if reflect.DeepEqual(cfg, s.snapshotRefreshConfig()) {
			break
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d repository fetches failed: %w", len(errs), errs[0])
	}
	return nil
}

func fetchEndpointLost(lost *sync.Map, addr string) bool {
	_, gone := lost.Load(addr)
	return gone
}

// configuredClones lists, in configured order, the repos of cfg that have a
// clone on disk.
func configuredClones(cfg *config.Config) []repoRef {
	var clones []repoRef
	for _, source := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[source]
		for _, repo := range src.OrderedRepoKeys() {
			if git.IsRepo(status.RepoPath(cfg, source, repo, src.Repos[repo])) {
				clones = append(clones, repoRef{source, repo})
			}
		}
	}
	return clones
}

// credentialSweepDue reports whether the fetch cycle checks the
// credentials: at most every credentialSweepMinInterval, unless the last
// sweep found an account offline or a credential changed since.
func (s *localSession) credentialSweepDue() bool {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	return s.lastCredentialSweep.IsZero() || time.Since(s.lastCredentialSweep) >= credentialSweepMinInterval
}

func (s *localSession) verifyRefreshCredentials(cfg *config.Config) {
	started := time.Now()
	s.probeMu.Lock()
	generation := s.credentialSweepGen
	s.probeMu.Unlock()
	results := make(map[string]CredentialStatus, len(cfg.Accounts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	ctx := s.refreshContext()
	for key := range cfg.Accounts {
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			continue
		}
		wg.Go(func() {
			defer func() { <-sem }()
			result := s.credentialVerify(cfg, key)
			mu.Lock()
			results[key] = result
			mu.Unlock()
		})
	}
	wg.Wait()
	offline := ctx.Err() != nil
	for _, result := range results {
		offline = offline || result.Status == credential.StatusOffline.String()
	}
	s.probeMu.Lock()
	if !offline && generation == s.credentialSweepGen {
		s.lastCredentialSweep = started
	}
	s.probeMu.Unlock()
	current := s.snapshotRefreshConfig()
	for key, result := range results {
		if !s.credentialStillCurrent(cfg, key, result.revision) {
			delete(results, key)
		}
	}
	if reflect.DeepEqual(cfg.Accounts, current.Accounts) && reflect.DeepEqual(cfg.Global, current.Global) {
		emit(s.shell.newOperation(), "credentials:updated", results)
	}
}

func (s *localSession) credentialVerify(cfg *config.Config, key string) CredentialStatus {
	for {
		acct, ok := cfg.Accounts[key]
		if !ok {
			return CredentialStatus{Status: "error", Message: "account not found"}
		}
		s.mu.Lock()
		revision := s.credentialRevision[key]
		s.mu.Unlock()
		checkIdentity := credentialCheckIdentity(cfg, key, revision)
		identity := key + "\x00" + checkIdentity
		s.refreshMu.Lock()
		if s.credentialRuns == nil {
			s.credentialRuns = make(map[string]*credentialFlight)
		}
		if active := s.credentialRuns[identity]; active != nil {
			s.refreshMu.Unlock()
			<-active.done
			if s.credentialStillCurrent(cfg, key, revision) {
				return active.result
			}
			cfg = s.snapshotRefreshConfig()
			continue
		}
		call := &credentialFlight{done: make(chan struct{})}
		s.credentialRuns[identity] = call
		s.refreshMu.Unlock()
		check := credential.CheckContext
		if s.refreshHooks != nil && s.refreshHooks.credential != nil {
			check = s.refreshHooks.credential
		}
		ctx, cancel := context.WithTimeout(s.refreshContext(), 30*time.Second)
		started := time.Now()
		var r credential.StatusResult
		if !s.reachable(ctx, serverAddr(acct)) {
			// The server is not there: say so at once instead of letting
			// the check, and its retries, time out against it.
			r = credential.StatusResult{Primary: credential.StatusOffline, Overall: credential.StatusOffline,
				PrimaryDetail: userMsg(errServerUnreachable), PrimaryFailure: errServerUnreachable}
		} else if r = check(ctx, acct, key, cfg); r.Overall == credential.StatusOffline {
			// Offline is a network failure (refused, unreachable, DNS):
			// retry with backoff to ride out a refusal right after launch
			// or a short disconnect. Authentication errors aren't retried:
			// a rejected token stays rejected, and repeated failed logins
			// can trip a provider's rate limits.
			retryWithBackoff(ctx, started, func() bool {
				r = check(ctx, acct, key, cfg)
				return r.Overall == credential.StatusOffline
			})
		}
		completed := ctx.Err() == nil
		cancel()
		result := CredentialStatus{Status: r.Overall.String(), Message: userText(r.PrimaryDetail), Primary: r.Primary.String(), PrimaryMsg: userText(r.PrimaryDetail), PAT: r.PAT.String(), PATMsg: userText(r.PATDetail), Problem: problem(r.PrimaryFailure), revision: revision}
		if !r.ExpiresAt.IsZero() {
			result.ExpiresAt = r.ExpiresAt.UTC().Format(time.RFC3339)
		}
		s.refreshMu.Lock()
		if !started.Before(s.proofChecks[key].started) {
			verification := heal.Verification{Failed: true}
			if cached := s.proofChecks[key]; cached.identity == checkIdentity {
				verification.CheckedAt, verification.ExpiresAt = cached.value.CheckedAt, cached.value.ExpiresAt
			}
			if completed && r.Primary == credential.StatusOK {
				verification = heal.Verification{CheckedAt: time.Now(), ExpiresAt: r.ExpiresAt}
			}
			if s.proofChecks == nil {
				s.proofChecks = make(map[string]proofVerification)
			}
			s.proofChecks[key] = proofVerification{identity: checkIdentity, started: started, value: verification}
		}
		call.result = result
		delete(s.credentialRuns, identity)
		close(call.done)
		s.refreshMu.Unlock()
		if completed {
			s.rememberCredentialStatus(key, revision, r.Overall.String())
		}
		if s.credentialStillCurrent(cfg, key, revision) || s.refreshContext().Err() != nil {
			return result
		}
		cfg = s.snapshotRefreshConfig()
	}
}

func (s *localSession) credentialStillCurrent(cfg *config.Config, key string, revision uint64) bool {
	s.mu.Lock()
	sameRevision := s.credentialRevision[key] == revision
	s.mu.Unlock()
	current := s.snapshotRefreshConfig()
	return sameRevision && reflect.DeepEqual(cfg.Accounts[key], current.Accounts[key]) && reflect.DeepEqual(cfg.Global.CredentialSSH, current.Global.CredentialSSH)
}

// bumpCredentialRevisionLocked marks a change of key's credentials. It is
// the one place that does, so it also makes the fetch cycle's next
// credential sweep run whatever its throttle says. Caller holds mu, which
// comes before probeMu.
func (s *localSession) bumpCredentialRevisionLocked(key string) {
	if s.credentialRevision == nil {
		s.credentialRevision = make(map[string]uint64)
	}
	s.credentialRevision[key]++
	delete(s.credentialStatus, key)
	s.probeMu.Lock()
	s.lastCredentialSweep = time.Time{}
	s.credentialSweepGen++
	s.probeMu.Unlock()
}

// rememberCredentialStatus keeps the status of key's completed check
// unless its credentials changed since the check began.
func (s *localSession) rememberCredentialStatus(key string, revision uint64, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.credentialRevision[key] != revision {
		return
	}
	if s.credentialStatus == nil {
		s.credentialStatus = make(map[string]string)
	}
	s.credentialStatus[key] = status
}

func (s *localSession) invalidateCredential(key string) {
	s.mu.Lock()
	s.bumpCredentialRevisionLocked(key)
	s.mu.Unlock()
	s.probeMu.Lock()
	s.lastProbeAt = time.Time{}
	s.probeMu.Unlock()
}

// CredentialVerify is explicitly fresh after each completed check; only active work is shared.
func (a *sessionAPI) CredentialVerify(key string) CredentialStatus {
	return a.be().CredentialVerify(key)
}

// credentialVerifyLocal is the local backend's CredentialVerify.
func (s *localSession) credentialVerifyLocal(key string) CredentialStatus {
	s.refreshMu.Lock()
	if s.refreshClosed {
		s.refreshMu.Unlock()
		return CredentialStatus{Status: "offline", Message: context.Canceled.Error()}
	}
	s.refreshWG.Add(1)
	s.refreshMu.Unlock()
	defer s.refreshWG.Done()
	return s.credentialVerify(s.snapshotRefreshConfig(), key)
}

// I coalesce stale reconcile requests into one follow-up after the current
// refresh. The follow-up cannot schedule itself again when edits keep landing.
func (s *localSession) retryReconcileAfterRefresh() {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refreshClosed {
		return
	}
	s.mu.Lock()
	if s.reconcilePending {
		s.mu.Unlock()
		return
	}
	s.reconcilePending = true
	s.mu.Unlock()
	ctx := s.refreshContextLocked()
	var waits []<-chan struct{}
	if s.fetchRun != nil {
		waits = append(waits, s.fetchRun.done)
	}
	if s.statusRun != nil {
		waits = append(waits, s.statusRun.done)
	}
	s.refreshWG.Go(func() {
		defer func() {
			s.mu.Lock()
			s.reconcilePending = false
			s.mu.Unlock()
		}()
		for _, done := range waits {
			select {
			case <-ctx.Done():
				return
			case <-done:
			}
		}
		if ctx.Err() == nil {
			s.runReconcilePass(false)
		}
	})
}
