package main

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/diag"
	"github.com/LuisPalacios/gitbox/pkg/mirror"
	"github.com/LuisPalacios/gitbox/pkg/reconcile"
	"github.com/LuisPalacios/gitbox/pkg/workspace"
)

// localSession holds the state of the machine this process runs on: the
// config core and every field mu guards (#353). App embeds it, so the fields
// are promoted and the receivers stay on *App until they move here. No field
// name may appear in both structs, or App's would shadow the promoted one
// (TestAppAndLocalSessionShareNoFieldNames).
type localSession struct {
	// mu guards the config core and every field below it.
	mu      sync.Mutex
	cfg     *config.Config
	cfgPath string
	// cfgLoaded is true if the config was loaded from disk (safe to save back).
	cfgLoaded bool
	// cfgLoadError is non-empty if the config exists but failed to parse.
	cfgLoadError string
	// cfgBase identifies the config bytes observed at the last load or save.
	cfgBase        config.FileRevision
	configRevision uint64
	// testFirstRun loads the test fixture with no roots, for the
	// first-launch wizard; initLocal clears it.
	testFirstRun bool
	// hostLog is where a gitbox-server writes for a human; nil elsewhere.
	hostLog io.Writer
	// discoverMirrors replaces mirror.DiscoverMirrors in tests.
	discoverMirrors func(context.Context, *config.Config, func(mirror.DiscoverProgress)) ([]mirror.DiscoveryResult, error)

	sweepPreview       *pendingSweep
	credentialFindings []credential.Finding // cached metadata-only audit
	reconcilePending   bool                 // one asynchronous stale-plan retry

	// upstreamGone tracks repos discovered to be missing from the provider
	// (deleted, archived private, lost access). Populated by fetch errors
	// matching git.IsUpstreamGoneError and by provider.RepoExists probes.
	// Keyed by "<sourceKey>/<repoKey>". Cleared when a fetch succeeds or
	// a RepoExists probe returns true. It outlives the process only inside
	// a fresh status snapshot (#360); past that window the next fetch
	// finds it again.
	upstreamGone       map[string]bool
	upstreamRevision   map[string]uint64
	credentialRevision map[string]uint64
	// credentialStatus is the status enum of each account's last completed
	// credential check, while its credentials stay as checked; diagnostics
	// report it (#475). It never holds a message.
	credentialStatus map[string]string
	statusNetwork    map[statusRepoKey]statusNetworkChecks
	pullRepairs      map[statusRepoKey]statusIdentity
	prs              prRefreshState
	// resume is the fresh status snapshot this run started from (#360).
	resume *statusResume
	// statusFreshnessWindow, set by the local window before the session
	// starts, keeps the session's status between launches and returns the
	// freshness window of the snapshot (status_snapshot.go). nil, as on a
	// server, keeps nothing.
	statusFreshnessWindow func() time.Duration

	// Cache collision checks for the configuration shown in Needs attention.
	pathAuditBase config.FileRevision
	pathConflicts []config.PathConflict
	pathsAudited  bool

	// reconcileMu serializes reconcile passes and manual adoptions (#149)
	// and guards the workspace state below. Take it before mu.
	// reconcileScan and reconcileClone replace reconcile.Plan and
	// Config.Clone in tests.
	reconcileMu      sync.Mutex
	reconcileScan    func(*config.Config) (reconcile.Result, error)
	reconcileClone   func(*config.Config) (*config.Config, error)
	workspaceSync    workspace.SyncState // guarded by reconcileMu
	workspaceUnknown []string            // guarded by reconcileMu

	// refreshMu guards the refresh lifecycle and every flight below it: the
	// shared status sweep and its cache, the fetch cycle, the per-clone
	// fetches, the credential checks and their proofs, and the pull plans.
	// Take it before mu. The lifecycle is a run: refreshClosed is set from
	// stopRefresh until startRefresh opens the next run (#373), and
	// refreshDrained, once the run closed, is closed when its last worker
	// in refreshWG returned.
	refreshMu          sync.Mutex
	refreshCtx         context.Context
	refreshCancel      context.CancelFunc
	refreshClosed      bool
	refreshDrained     chan struct{}
	refreshWG          sync.WaitGroup
	statusRun          *statusFlight
	cachedStatus       []StatusResult
	cachedStatusConfig *config.Config
	fetchRun           *fetchFlight
	repoFetches        map[string]*repoFetchFlight
	credentialRuns     map[string]*credentialFlight
	proofChecks        map[string]proofVerification
	pullPlans          []pendingPullPlan
	// refreshHooks replaces the git, credential and network work in tests.
	refreshHooks *refreshHooks
	// fetches hands out the per-host transfer slots of fetches and pulls.
	fetches fetchDispatcher
	// planner queues every fetch of the session (planner.go).
	planner fetchPlanner
	// fresh is what the session's freshness choices resolved to, viewers
	// who looks at the session and whether they are away, and sweep the
	// idle sweep that runs while they are (#436, freshness_settings.go,
	// idle_sweep.go).
	fresh   sessionFreshness
	viewers awayTracker
	sweep   idleSweep

	// tokenMu guards apiTokens, the API token of each account (api_token.go).
	tokenMu   sync.Mutex
	apiTokens map[string]apiTokenEntry

	// probeMu serializes upstream-existence probes so a burst of
	// RefreshStatus calls from the frontend doesn't spawn N concurrent
	// API sweeps. Separate from mu because probing takes seconds and
	// would block every other state read. Take mu first when both are held.
	probeMu     sync.Mutex
	probeFlight *upstreamProbeFlight
	lastProbeAt time.Time
	// lastCredentialSweep is when the fetch cycle's credential sweep last
	// completed with no account offline; credentialSweepGen counts the
	// credential edits that make the next cycle check again. Guarded by
	// probeMu.
	lastCredentialSweep time.Time
	credentialSweepGen  uint64

	// network knows which servers this session reaches: see network.go.
	network networkGuard

	// maintenanceMu is the account maintenance lock: credential and account
	// edits hold it exclusively, clone repair and PR workers read under it.
	// Take it before mu. repairPaths is the per-clone gate of fetches,
	// pulls, clones and repairs (pathgate.go); prepareClone takes the gate
	// before the read side of maintenanceMu.
	maintenanceMu sync.RWMutex
	repairPaths   pathGate

	// credentialAuditMu serializes credential audits, so concurrent System
	// check requests never cache a stale result in credentialFindings.
	credentialAuditMu sync.Mutex

	// harnessMu serializes AI harness detection; lastHarnessSyncAt is when
	// the last one finished, guarded by mu. Take harnessMu before mu.
	harnessMu         sync.Mutex
	lastHarnessSyncAt time.Time

	// sessionTasks schedules the session's periodic checks (#374): tool
	// detection, which belongs to the host where the tools run, and the
	// fleet checks, on the session's own periodic_sync interval. A run of
	// it lasts no longer than the session's run; the shell's checks live
	// in a registry of its own and outlast a restart of the session.
	sessionTasks taskRegistry

	// shell is the process that hosts the session: see shell.
	shell shell
}

// shell is everything a session borrows from the process that hosts it
// (#353): the event stream its events go out on, the diagnostics activity,
// the startup timing, whether the
// process runs read-only or in test mode, and the backend's fetch cycle. It
// is the session's only way out to the window: no session file imports the
// Wails runtime (TestSessionFilesDoNotImportWails), and dialogs and window
// queries stay on the window side (shell.go), because no session method
// opens a dialog or asks about the window. *App, the window process,
// implements it; every App constructor binds it
// (TestAppConstructorsAllocateLocalSession). gitbox-server hosts its session
// on a headlessShell (session_headless.go), with no App at all
// (TestServerBuildsNoShellParts).
type shell interface {
	// newOperation starts an event operation on the shell's event stream.
	newOperation() eventOperation
	// operationStream is that event stream.
	operationStream() *eventStream
	// bumpEventRevision increments *revision and stamps it on the shell's
	// event stream, both under the stream's lock, so the events that follow
	// carry the new config revision.
	bumpEventRevision(revision *uint64)
	// recordActivity adds one operation to the diagnostics activity.
	recordActivity(code diag.OperationCode, started, finished time.Time, queueDepth *int, path string, err error)
	// markStartup records a startup milestone of the window.
	markStartup(stage string)
	// isReadOnly reports whether the process runs read-only: the session
	// must not save the config or repair clones.
	isReadOnly() bool
	// inTestMode reports whether the process was launched with --test-mode.
	inTestMode() bool
}

// newLocalSession allocates a session hosted by the window process a.
func newLocalSession(a *App) *localSession { return &localSession{shell: a} }

func (a *App) recordActivity(code diag.OperationCode, started, finished time.Time, queueDepth *int, path string, err error) {
	a.diagnostics.Record(code, started, finished, queueDepth, path, err)
}

func (a *App) isReadOnly() bool { return a.readOnly }

func (a *App) inTestMode() bool { return a.testMode }

func (a *App) markStartup(stage string) { a.timing.mark(stage) }

func (a *App) bumpEventRevision(revision *uint64) { a.eventStream.bumpRevision(revision) }
