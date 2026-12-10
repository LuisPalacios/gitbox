package main

import (
	"time"

	"github.com/LuisPalacios/gitbox/pkg/freshness/probe"
)

// Background check and focus refresh intervals.
const (
	updateCheckInterval = 6 * time.Hour
	harnessInitialDelay = 2 * time.Second
	harnessSyncInterval = 10 * time.Minute
	harnessMinInterval  = time.Minute
	probeMinInterval    = time.Minute
)

// How long each kind of work may take. Everything is also cancelled when
// the app closes, and network work when its server stops answering; these
// bounds catch the command that neither finishes nor fails.
const (
	// statusTimeout bounds the local status check of one clone.
	statusTimeout = 20 * time.Second
	// fetchTimeout and pullTimeout bound one fetch and one pull.
	fetchTimeout = 120 * time.Second
	pullTimeout  = 120 * time.Second
	// healReadTimeout bounds the reads of a clone's configuration before a
	// fetch or a pull.
	healReadTimeout = 15 * time.Second
	// shutdownWait is how long closing the app waits for work in flight to
	// stop. That work was already cancelled, and its processes with it.
	shutdownWait = 5 * time.Second
)

// I bound fetches across single-clone and bulk requests. Tune the per-host
// starting point with the fetch-all benchmark that blackholes one host.
const (
	fetchAllConcurrency     = 8
	fetchPerHostConcurrency = 2
)

// The quick check (#435). freshnessReadConcurrency bounds the local ref
// reads of a cycle, one git process per clone. headsQueryTimeout is the
// bound of one lightweight query (probe.QueryTimeout, its only owner): the
// limiter applies it to each git ls-remote from when it holds its transfer
// slot, and a query that reaches it marks its server lost for the rest of
// the cycle, as a fetch that times out does. A provider batch gets the same
// bound per request from the probe, and a request that reaches it only
// sends its clones to the fallback fetch, because the API host is not the
// git host.
const (
	freshnessReadConcurrency = 8
	headsQueryTimeout        = probe.QueryTimeout
)

// Cadences no fleet check runs faster than, whatever the quick check
// interval: the credential sweep of the fetch cycle, and the PR refresh
// task.
const (
	credentialSweepMinInterval = 5 * time.Minute
	fleetSideMinInterval       = 5 * time.Minute
)

// apiTokenTTL is how long the session reuses an account's resolved API
// token while its credential revision and credential file stay the same.
// It bounds a token that changed outside gitbox, such as a GCM refresh.
const apiTokenTTL = 10 * time.Minute

// A clone has no bound: its size is not known in advance. It is cancelled
// when the app closes, and a remote clone when its connection ends.
//
// createRepoTimeout bounds the provider call that creates a repository,
// and reconcileBound a reconcile pass over every root.
const (
	createRepoTimeout = 30 * time.Second
	reconcileBound    = 2 * time.Minute
)

// remoteUnbounded are the calls to a gitbox-server with no deadline: the
// work has none, and the connection's pings tell a dead host.
var remoteUnbounded = map[string]bool{
	"CloneRepo": true,
	// Individual git and provider calls are bounded. A complete pass may
	// take several of those bounds and stops with its window or connection.
	"RunFleetCheck": true,
	"PullAll":       true,
}

// A call to a gitbox-server may take as long as the work it asks for, plus
// remoteCallMargin for the round trip. remoteWorkBounds lists the methods
// whose work has its own bound; the rest get remoteDefaultBound.
const (
	remoteCallMargin   = 5 * time.Second
	remoteDefaultBound = fetchTimeout
)

var remoteWorkBounds = map[string]time.Duration{
	// The repository mutations (#295), as long as their work may take.
	"PullRepo": healReadTimeout + pullTimeout + fetchTimeout,
	// Save version and Publish (#550): a commit with its hooks and signing,
	// and a push after its own fetch.
	"CommitChanges":    healReadTimeout + commitTimeout,
	"PushBranch":       healReadTimeout + fetchTimeout + 2*healReadTimeout + pushTimeout,
	"CreateNewRepo":    createRepoTimeout,
	"Reconcile":        reconcileBound,
	"AdoptClones":      reconcileBound,
	"TidyClones":       reconcileBound,
	"DeleteAccount":    reconcileBound,
	"DeleteRepoFolder": statusTimeout,
	"StopTrackingRepo": statusTimeout,
	"ConfirmSweep":     statusTimeout,
	// A branch switch (#549), then the status check that reports it.
	"SwitchBranch": switchTimeout + healReadTimeout,
	// The token credentials (#242): a store or a type change reconfigures
	// every clone of the account.
	"CredentialStoreToken": reconcileBound,
	"ChangeCredentialType": reconcileBound,
	"CredentialDelete":     statusTimeout,
	"CredentialSetupGCM":   healReadTimeout,
	// The SSH keys (#244): ssh-keygen, a connection test of up to 15 s and
	// every clone of the account reconfigured; the agent report runs
	// ssh-add for at most 5 s.
	"CredentialSetupSSH":             reconcileBound,
	"CredentialRegenerateSSH":        reconcileBound,
	"CredentialSSHAgentReport":       healReadTimeout,
	"GetConfig":                      healReadTimeout,
	"GetStartupSnapshot":             healReadTimeout,
	"ReloadConfig":                   healReadTimeout,
	"GetCollapsed":                   healReadTimeout,
	"GetOS":                          healReadTimeout,
	"GetConfigPath":                  healReadTimeout,
	"IsFirstRun":                     healReadTimeout,
	"GetConfigLoadError":             healReadTimeout,
	"ListConfigBackups":              healReadTimeout,
	"ListRoots":                      healReadTimeout,
	"SuggestAccountKey":              healReadTimeout,
	"AccountDeletionImpact":          healReadTimeout,
	"AccountCheck":                   healReadTimeout,
	"AccountRenamePlan":              healReadTimeout,
	"CloneTidyPlan":                  healReadTimeout,
	"GetNestedScanDepth":             healReadTimeout,
	"RepoNesting":                    healReadTimeout,
	"GetPRSettings":                  healReadTimeout,
	"GetCheckGlobalGitignore":        healReadTimeout,
	"RecommendedGlobalGitignoreBody": healReadTimeout,
	"GetTokenGuide":                  healReadTimeout,
	"OpenAccountInBrowser":           healReadTimeout,
	"OpenRepoInBrowser":              healReadTimeout,
	"GetRepoDetail":                  statusTimeout,
	"GetRepoGraph":                   graphReadTimeout,
	"GetCommitDetail":                graphReadTimeout,
	"GetGraphActions":                statusTimeout,
	"GetCommitPlan":                  statusTimeout + healReadTimeout,
	"PreviewSweep":                   statusTimeout,
	"RepoWorkspaceFiles":             statusTimeout,
	"CheckGlobalIdentity":            statusTimeout,
	"IsGlobalGCMConfigNeeded":        statusTimeout,
	"CheckGlobalGCMConfig":           statusTimeout,
	"CheckGlobalGitignore":           statusTimeout,
}
