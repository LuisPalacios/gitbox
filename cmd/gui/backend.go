package main

import (
	"context"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/gitignore"
	"github.com/LuisPalacios/gitbox/pkg/identity"
	"github.com/LuisPalacios/gitbox/pkg/ops"
)

// Backend is the work half of the app: config, git, credentials and
// providers, on the host that has the data. The frontend never knows which
// implementation it talks to. localBackend runs the work in this process;
// remote mode (#233) adds an implementation that calls a gitbox-server over
// SSH. Client-only behaviour (window, updater, dialogs, launching local
// apps) stays outside, in the local shell (shell.go).
type Backend interface {
	// Init loads the host's config. Close stops its workers. Neither is Wails-bound.
	Init(ctx context.Context)
	Close()
	RunFleetCheck(context.Context, string) error
	// The fleet checks a host's daemon runs on its own (#247).
	SetFleetSchedule(interval string) error
	FleetSchedule() []ScheduledTaskDTO

	// The REMOTE and MIXED entry points of classification.go, with the
	// signatures of their Wails-bound methods on *App.
	AccountDeletionImpact(accountKey string) AccountDeletionImpactDTO
	AcknowledgeConfigError()
	AddAccount(req AddAccountRequest) error
	AddDiscoveredRepos(key string, repoNames []string) error
	AddDiscoveredReposToFolder(key string, repoNames []string, cloneFolder string) error
	AddMirrorGroup(key, accountSrc, accountDst string) error
	AddMirrorRepo(mirrorKey, repoKey, direction, origin string) error
	AddRoot(path string) error
	AdoptClones(reqs []AdoptRequestDTO) ReconcileDTO
	ApplyDiscoveredMirrors() error
	ChangeCredentialType(accountKey, newType, token string) (ops.StepReport, error)
	CheckGlobalGCMConfig() credential.GlobalGCMConfigStatus
	CheckGlobalGitignore() (gitignore.Status, error)
	CheckGlobalIdentity() identity.GlobalIdentityStatus
	CheckMirrorCredentials(accountKey string) MirrorCredentialCheck
	CloneRepo(sourceKey, repoKey, root string)
	ConfirmSweep(sourceKey, repoKey string, selection SweepPreviewDTO) SweepDeleteDTO
	CreateNewRepo(accountKey, owner, repoName, description string, private, cloneAfter bool, root string) error
	CredentialDelete(accountKey string) CredentialSetupResult
	CredentialRegenerateSSH(accountKey string) CredentialSetupResult
	CredentialSSHAgentReport(accountKey string) SSHAgentReportDTO
	CredentialSetupGCM(accountKey string) CredentialSetupResult
	CredentialSetupSSH(accountKey string) CredentialSetupResult
	CredentialStoreToken(accountKey, token string) CredentialSetupResult
	CredentialVerify(key string) CredentialStatus
	DeleteAccount(accountKey string, removeFolders bool) ([]string, error)
	DeleteMirrorGroup(key string) error
	DeleteMirrorRepo(mirrorKey, repoKey string) error
	DeleteRepoFolder(sourceKey, repoKey string) error
	StopTrackingRepo(sourceKey, repoKey string) error
	DiscardAccount(accountKey string) error
	Discover(accountKey string)
	DiscoverMirrors()
	DoctorPrecheck(credentialType string) DoctorPrecheckDTO
	DoctorRun() DoctorReport
	FetchAllRepos() error
	FetchRepo(sourceKey, repoKey string)
	FixGlobalGCMConfig() error
	BeginStatus(passID uint64) error
	GetAllStatus() []StatusResult
	GetCheckGlobalGitignore() bool
	GetCollapsed() config.CollapsedState
	GetConfig() (ConfigDTO, error)
	GetConfigLoadError() string
	GetConfigPath() string
	GetMirrorStatus(mirrorKey string)
	GetNestedScanDepth() int
	GetOS() string
	GetPRSettings() PRSettingsDTO
	GetPRsForRepo(sourceKey, repoKey string) PRSummaryDTO
	GetPeriodicSync() string
	GetRepoDetail(sourceKey, repoKey string) RepoDetail
	GetIdentityProof(source, repo string) (IdentityProofDTO, error)
	RepairRepoIdentity(source, repo string) error
	GetStartupSnapshot() (StartupSnapshot, error)
	GetTokenGuide(accountKey string) TokenGuideInfo
	IgnoreClone(path string, ignore bool) error
	PreviewRoot(path string) (OnboardingRootPreviewDTO, error)
	PreviewClonePath(source, repo string) (string, error)
	AdoptFirstProject(account, repo, path string) (bool, error)
	InitRoot(folder string) error
	InstallGlobalGitignore() (gitignore.InstallResult, error)
	IsFirstRun() bool
	IsGlobalGCMConfigNeeded() bool
	ListAccountOrgs(accountKey string) ([]string, error)
	ListConfigBackups() []ConfigBackupInfo
	ValidateRemotePath(p string) RemotePathDTO
	ListRemoteRepos(accountKey string) []DiscoverResult
	ListRoots() []RootDTO
	// AccountFolder resolves an account's folder on the host, for the
	// client to open (#243). It is not Wails-bound: OpenAccountInApp,
	// OpenAccountProfile and OpenAccountInAIHarness of a remote window use
	// it (backendOnlyClass).
	AccountFolder(accountKey string) (string, error)
	OpenAccountFolder(accountKey string) error
	OpenAccountInAIHarness(accountKey string, command string, args []string) error
	OpenAccountInApp(accountKey string, command string) error
	// OpenAccountInBrowser and OpenRepoInBrowser resolve the link only: the
	// window's machine opens it (external.go).
	OpenAccountInBrowser(accountKey string) (string, error)
	OpenAccountProfile(accountKey, profileID string) error
	OpenRepoInBrowser(sourceKey, repoKey string) (string, error)
	PreviewSweep(sourceKey, repoKey string) SweepPreviewDTO
	PreviewPullAll() (PullPlanDTO, error)
	PullAll(run, planID string)
	PullRepo(sourceKey, repoKey string)
	RecommendedGlobalGitignoreBody() string
	Reconcile() ReconcileDTO
	RedetectProfiles() (ConfigDTO, error)
	RefreshAIHarnesses()
	RefreshAllPRs()
	RefreshStatus()
	ReloadConfig() (ConfigDTO, error)
	RemoveGlobalIdentity() error
	RemoveRoot(path string, forget bool) (RemoveRootDTO, error)
	RenameAccount(oldKey, newKey string) (ops.StepReport, error)
	RepairConfig() ConfigRepairResult
	RepoNesting() map[string]string
	RepoWorkspaceFiles(sourceKey, repoKey string) []string
	RestoreFromBackup(backupPath string) ConfigRepairResult
	ScanFolderForClones(path string) []OrphanRepoDTO
	SetCheckGlobalGitignore(enabled bool) error
	SetCollapsed(state config.CollapsedState) error
	SetDefaultRoot(path string) error
	SetNestedScanDepth(depth int) error
	SetPRBadgesEnabled(enabled bool) error
	SetPRIncludeDrafts(enabled bool) error
	SetPeriodicSync(interval string) error
	SetRepoContainer(sourceKey, repoKey string, container bool) error
	SetRepoWorkspace(sourceKey, repoKey, file string) error
	SetupMirrorRepo(mirrorKey, repoKey string)
	SuggestAccountKey(provider, username string) string
	SyncAIHarnesses() bool
	UpdateAccount(req UpdateAccountRequest) error
}

// localBackend serves Backend from this process's session. It owns no
// state: every method calls the session's body (#353).
type localBackend struct{ s *localSession }

func (b localBackend) Init(ctx context.Context) { b.s.startSession(ctx) }
func (b localBackend) Close()                   { b.s.closeSession() }

func (b localBackend) AccountDeletionImpact(accountKey string) AccountDeletionImpactDTO {
	return b.s.accountDeletionImpactLocal(accountKey)
}
func (b localBackend) AcknowledgeConfigError() { b.s.acknowledgeConfigErrorLocal() }
func (b localBackend) AddAccount(req AddAccountRequest) error {
	return b.s.addAccountLocal(req)
}
func (b localBackend) AddDiscoveredRepos(key string, repoNames []string) error {
	return b.s.addDiscoveredReposLocal(key, repoNames)
}
func (b localBackend) AddDiscoveredReposToFolder(key string, repoNames []string, cloneFolder string) error {
	return b.s.addDiscoveredReposToFolderLocal(key, repoNames, cloneFolder)
}
func (b localBackend) AddMirrorGroup(key, accountSrc, accountDst string) error {
	return b.s.addMirrorGroupLocal(key, accountSrc, accountDst)
}
func (b localBackend) AddMirrorRepo(mirrorKey, repoKey, direction, origin string) error {
	return b.s.addMirrorRepoLocal(mirrorKey, repoKey, direction, origin)
}
func (b localBackend) AddRoot(path string) error {
	return b.s.addRootLocal(path)
}
func (b localBackend) AdoptClones(reqs []AdoptRequestDTO) ReconcileDTO {
	return b.s.adoptClonesLocal(reqs)
}
func (b localBackend) ApplyDiscoveredMirrors() error { return b.s.applyDiscoveredMirrorsLocal() }
func (b localBackend) ChangeCredentialType(accountKey, newType, token string) (ops.StepReport, error) {
	return b.s.changeCredentialTypeLocal(accountKey, newType, token)
}
func (b localBackend) CheckGlobalGCMConfig() credential.GlobalGCMConfigStatus {
	return b.s.checkGlobalGCMConfigLocal()
}
func (b localBackend) CheckGlobalGitignore() (gitignore.Status, error) {
	return b.s.checkGlobalGitignoreLocal()
}
func (b localBackend) CheckGlobalIdentity() identity.GlobalIdentityStatus {
	return b.s.checkGlobalIdentityLocal()
}
func (b localBackend) CheckMirrorCredentials(accountKey string) MirrorCredentialCheck {
	return b.s.checkMirrorCredentialsLocal(accountKey)
}
func (b localBackend) CloneRepo(sourceKey, repoKey, root string) {
	b.s.cloneRepoLocal(sourceKey, repoKey, root)
}
func (b localBackend) ConfirmSweep(sourceKey, repoKey string, selection SweepPreviewDTO) SweepDeleteDTO {
	return b.s.confirmSweepLocal(sourceKey, repoKey, selection)
}
func (b localBackend) CreateNewRepo(accountKey, owner, repoName, description string, private, cloneAfter bool, root string) error {
	return b.s.createNewRepoLocal(accountKey, owner, repoName, description, private, cloneAfter, root)
}
func (b localBackend) CredentialDelete(accountKey string) CredentialSetupResult {
	return b.s.credentialDeleteLocal(accountKey)
}
func (b localBackend) CredentialRegenerateSSH(accountKey string) CredentialSetupResult {
	return b.s.credentialRegenerateSSHLocal(accountKey)
}
func (b localBackend) CredentialSSHAgentReport(accountKey string) SSHAgentReportDTO {
	return b.s.credentialSSHAgentReportLocal(accountKey)
}
func (b localBackend) CredentialSetupGCM(accountKey string) CredentialSetupResult {
	return b.s.credentialSetupGCMLocal(accountKey)
}
func (b localBackend) CredentialSetupSSH(accountKey string) CredentialSetupResult {
	return b.s.credentialSetupSSHLocal(accountKey)
}
func (b localBackend) CredentialStoreToken(accountKey, token string) CredentialSetupResult {
	return b.s.credentialStoreTokenLocal(accountKey, token)
}
func (b localBackend) CredentialVerify(key string) CredentialStatus {
	return b.s.credentialVerifyLocal(key)
}
func (b localBackend) DeleteAccount(accountKey string, removeFolders bool) ([]string, error) {
	return b.s.deleteAccountLocal(accountKey, removeFolders)
}
func (b localBackend) DeleteMirrorGroup(key string) error { return b.s.deleteMirrorGroupLocal(key) }
func (b localBackend) DeleteMirrorRepo(mirrorKey, repoKey string) error {
	return b.s.deleteMirrorRepoLocal(mirrorKey, repoKey)
}
func (b localBackend) DeleteRepoFolder(sourceKey, repoKey string) error {
	return b.s.deleteRepoFolderLocal(sourceKey, repoKey)
}
func (b localBackend) StopTrackingRepo(sourceKey, repoKey string) error {
	return b.s.stopTrackingRepoLocal(sourceKey, repoKey)
}
func (b localBackend) DiscardAccount(accountKey string) error {
	return b.s.discardAccountLocal(accountKey)
}
func (b localBackend) Discover(accountKey string) { b.s.discoverLocal(accountKey) }
func (b localBackend) DiscoverMirrors()           { b.s.discoverMirrorsLocal() }
func (b localBackend) DoctorPrecheck(credentialType string) DoctorPrecheckDTO {
	return b.s.doctorPrecheckLocal(credentialType)
}
func (b localBackend) DoctorRun() DoctorReport             { return b.s.doctorRunLocal() }
func (b localBackend) FetchAllRepos() error                { return b.s.fetchAllReposLocal() }
func (b localBackend) FetchRepo(sourceKey, repoKey string) { b.s.fetchRepoLocal(sourceKey, repoKey) }
func (b localBackend) FixGlobalGCMConfig() error           { return b.s.fixGlobalGCMConfigLocal() }
func (b localBackend) BeginStatus(passID uint64) error {
	b.s.requestStatusStream(false, false, passID)
	return nil
}
func (b localBackend) GetAllStatus() []StatusResult { return b.s.getAllStatusLocal() }
func (b localBackend) GetCheckGlobalGitignore() bool {
	return b.s.getCheckGlobalGitignoreLocal()
}
func (b localBackend) GetCollapsed() config.CollapsedState { return b.s.getCollapsedLocal() }
func (b localBackend) GetConfig() (ConfigDTO, error)       { return b.s.getConfigLocal() }
func (b localBackend) GetConfigLoadError() string          { return b.s.getConfigLoadErrorLocal() }
func (b localBackend) GetConfigPath() string               { return b.s.getConfigPathLocal() }
func (b localBackend) GetMirrorStatus(mirrorKey string)    { b.s.getMirrorStatusLocal(mirrorKey) }
func (b localBackend) GetNestedScanDepth() int             { return b.s.getNestedScanDepthLocal() }
func (b localBackend) GetOS() string                       { return b.s.getOSLocal() }
func (b localBackend) GetPRSettings() PRSettingsDTO        { return b.s.getPRSettingsLocal() }
func (b localBackend) GetPRsForRepo(sourceKey, repoKey string) PRSummaryDTO {
	return b.s.getPRsForRepoLocal(sourceKey, repoKey)
}
func (b localBackend) GetPeriodicSync() string { return b.s.getPeriodicSyncLocal() }
func (b localBackend) GetRepoDetail(sourceKey, repoKey string) RepoDetail {
	return b.s.getRepoDetailLocal(sourceKey, repoKey)
}
func (b localBackend) GetStartupSnapshot() (StartupSnapshot, error) {
	return b.s.getStartupSnapshotLocal()
}
func (b localBackend) GetTokenGuide(accountKey string) TokenGuideInfo {
	return b.s.getTokenGuideLocal(accountKey)
}
func (b localBackend) IgnoreClone(path string, ignore bool) error {
	return b.s.ignoreCloneLocal(path, ignore)
}
func (b localBackend) InitRoot(folder string) error {
	return b.s.initRootLocal(folder)
}
func (b localBackend) InstallGlobalGitignore() (gitignore.InstallResult, error) {
	return b.s.installGlobalGitignoreLocal()
}
func (b localBackend) IsFirstRun() bool { return b.s.isFirstRunLocal() }
func (b localBackend) IsGlobalGCMConfigNeeded() bool {
	return b.s.isGlobalGCMConfigNeededLocal()
}
func (b localBackend) ListAccountOrgs(accountKey string) ([]string, error) {
	return b.s.listAccountOrgsLocal(accountKey)
}
func (b localBackend) ListConfigBackups() []ConfigBackupInfo     { return b.s.listConfigBackupsLocal() }
func (b localBackend) ValidateRemotePath(p string) RemotePathDTO { return validateRemotePathLocal(p) }
func (b localBackend) ListRemoteRepos(accountKey string) []DiscoverResult {
	return b.s.listRemoteReposLocal(accountKey)
}
func (b localBackend) ListRoots() []RootDTO { return b.s.listRootsLocal() }
func (b localBackend) AccountFolder(accountKey string) (string, error) {
	return b.s.accountFolderLocal(accountKey)
}
func (b localBackend) OpenAccountFolder(accountKey string) error {
	return b.s.openAccountFolderLocal(accountKey)
}
func (b localBackend) OpenAccountInAIHarness(accountKey string, command string, args []string) error {
	return b.s.openAccountInAIHarnessLocal(accountKey, command, args)
}
func (b localBackend) OpenAccountInApp(accountKey string, command string) error {
	return b.s.openAccountInAppLocal(accountKey, command)
}
func (b localBackend) OpenAccountInBrowser(accountKey string) (string, error) {
	return b.s.openAccountInBrowserLocal(accountKey)
}
func (b localBackend) OpenAccountProfile(accountKey, profileID string) error {
	return b.s.openAccountProfileLocal(accountKey, profileID)
}
func (b localBackend) OpenRepoInBrowser(sourceKey, repoKey string) (string, error) {
	return b.s.openRepoInBrowserLocal(sourceKey, repoKey)
}
func (b localBackend) PreviewSweep(sourceKey, repoKey string) SweepPreviewDTO {
	return b.s.previewSweepLocal(sourceKey, repoKey)
}
func (b localBackend) PreviewPullAll() (PullPlanDTO, error) {
	return b.s.previewPullAllLocal(), nil
}
func (b localBackend) PullAll(run, planID string)         { b.s.pullAllLocal(run, planID) }
func (b localBackend) PullRepo(sourceKey, repoKey string) { b.s.pullRepoLocal(sourceKey, repoKey) }
func (b localBackend) RecommendedGlobalGitignoreBody() string {
	return b.s.recommendedGlobalGitignoreBodyLocal()
}
func (b localBackend) Reconcile() ReconcileDTO {
	return b.s.reconcileLocal()
}
func (b localBackend) RedetectProfiles() (ConfigDTO, error) { return b.s.redetectProfilesLocal() }
func (b localBackend) RefreshAIHarnesses()                  { b.s.refreshAIHarnessesLocal() }
func (b localBackend) RefreshAllPRs()                       { b.s.refreshAllPRsLocal() }
func (b localBackend) RefreshStatus()                       { b.s.refreshStatusLocal() }
func (b localBackend) ReloadConfig() (ConfigDTO, error)     { return b.s.reloadConfigLocal() }
func (b localBackend) RemoveGlobalIdentity() error {
	return b.s.removeGlobalIdentityLocal()
}
func (b localBackend) RemoveRoot(path string, forget bool) (RemoveRootDTO, error) {
	return b.s.removeRootLocal(path, forget)
}
func (b localBackend) RenameAccount(oldKey, newKey string) (ops.StepReport, error) {
	return b.s.renameAccountLocal(oldKey, newKey)
}
func (b localBackend) RepairConfig() ConfigRepairResult { return b.s.repairConfigLocal() }
func (b localBackend) RepoNesting() map[string]string   { return b.s.repoNestingLocal() }
func (b localBackend) RepoWorkspaceFiles(sourceKey, repoKey string) []string {
	return b.s.repoWorkspaceFilesLocal(sourceKey, repoKey)
}
func (b localBackend) RestoreFromBackup(backupPath string) ConfigRepairResult {
	return b.s.restoreFromBackupLocal(backupPath)
}
func (b localBackend) ScanFolderForClones(path string) []OrphanRepoDTO {
	return b.s.scanFolderForClonesLocal(path)
}
func (b localBackend) SetCheckGlobalGitignore(enabled bool) error {
	return b.s.setCheckGlobalGitignoreLocal(enabled)
}
func (b localBackend) SetCollapsed(state config.CollapsedState) error {
	return b.s.setCollapsedLocal(state)
}
func (b localBackend) SetDefaultRoot(path string) error {
	return b.s.setDefaultRootLocal(path)
}
func (b localBackend) SetNestedScanDepth(depth int) error {
	return b.s.setNestedScanDepthLocal(depth)
}
func (b localBackend) SetPRBadgesEnabled(enabled bool) error {
	return b.s.setPRBadgesEnabledLocal(enabled)
}
func (b localBackend) SetPRIncludeDrafts(enabled bool) error {
	return b.s.setPRIncludeDraftsLocal(enabled)
}
func (b localBackend) SetPeriodicSync(interval string) error {
	return b.s.setPeriodicSyncLocal(interval)
}
func (b localBackend) SetRepoContainer(sourceKey, repoKey string, container bool) error {
	return b.s.setRepoContainerLocal(sourceKey, repoKey, container)
}
func (b localBackend) SetRepoWorkspace(sourceKey, repoKey, file string) error {
	return b.s.setRepoWorkspaceLocal(sourceKey, repoKey, file)
}
func (b localBackend) SetupMirrorRepo(mirrorKey, repoKey string) {
	b.s.setupMirrorRepoLocal(mirrorKey, repoKey)
}
func (b localBackend) SuggestAccountKey(provider, username string) string {
	return b.s.suggestAccountKeyLocal(provider, username)
}
func (b localBackend) SyncAIHarnesses() bool { return b.s.syncAIHarnessesLocal() }
func (b localBackend) UpdateAccount(req UpdateAccountRequest) error {
	return b.s.updateAccountLocal(req)
}

// be returns the installed Backend, or the local one when none is set, so
// an App built as a bare struct (tests) keeps working.
func (a *App) be() Backend {
	if a.backend == nil {
		return localBackend{a.localSession}
	}
	return a.backend
}

// selectBackend picks the Backend of a window. A remote window (#239) gets
// the RemoteBackend of its session, which answers not_connected until the
// connection is up; every other window stays local.
func selectBackend(a *App) Backend {
	if a.remote != nil {
		return a.remote.backend
	}
	return localBackend{a.localSession}
}

func (b localBackend) GetIdentityProof(source, repo string) (IdentityProofDTO, error) {
	return b.s.getIdentityProofLocal(source, repo), nil
}

func (b localBackend) RepairRepoIdentity(source, repo string) error {
	return b.s.repairRepoIdentityLocal(source, repo)
}
