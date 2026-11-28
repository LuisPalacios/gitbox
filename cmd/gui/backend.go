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

// localBackend serves Backend from this process. It owns no state: every
// method calls the original body, which stays on *App.
type localBackend struct{ a *App }

func (b localBackend) Init(ctx context.Context) { b.a.initLocal(ctx) }
func (b localBackend) Close()                   { b.a.closeLocal() }

func (b localBackend) AccountDeletionImpact(accountKey string) AccountDeletionImpactDTO {
	return b.a.localSession.accountDeletionImpactLocal(accountKey)
}
func (b localBackend) AcknowledgeConfigError() { b.a.acknowledgeConfigErrorLocal() }
func (b localBackend) AddAccount(req AddAccountRequest) error {
	return b.a.localSession.addAccountLocal(req)
}
func (b localBackend) AddDiscoveredRepos(key string, repoNames []string) error {
	return b.a.addDiscoveredReposLocal(key, repoNames)
}
func (b localBackend) AddDiscoveredReposToFolder(key string, repoNames []string, cloneFolder string) error {
	return b.a.localSession.addDiscoveredReposToFolderLocal(key, repoNames, cloneFolder)
}
func (b localBackend) AddMirrorGroup(key, accountSrc, accountDst string) error {
	return b.a.addMirrorGroupLocal(key, accountSrc, accountDst)
}
func (b localBackend) AddMirrorRepo(mirrorKey, repoKey, direction, origin string) error {
	return b.a.addMirrorRepoLocal(mirrorKey, repoKey, direction, origin)
}
func (b localBackend) AddRoot(path string) error {
	return b.a.localSession.addRootLocal(path)
}
func (b localBackend) AdoptClones(reqs []AdoptRequestDTO) ReconcileDTO {
	return b.a.localSession.adoptClonesLocal(reqs, b.a.reconcileServices())
}
func (b localBackend) ApplyDiscoveredMirrors() error { return b.a.applyDiscoveredMirrorsLocal() }
func (b localBackend) ChangeCredentialType(accountKey, newType, token string) (ops.StepReport, error) {
	return b.a.localSession.changeCredentialTypeLocal(accountKey, newType, token)
}
func (b localBackend) CheckGlobalGCMConfig() credential.GlobalGCMConfigStatus {
	return b.a.localSession.checkGlobalGCMConfigLocal()
}
func (b localBackend) CheckGlobalGitignore() (gitignore.Status, error) {
	return b.a.localSession.checkGlobalGitignoreLocal()
}
func (b localBackend) CheckGlobalIdentity() identity.GlobalIdentityStatus {
	return b.a.localSession.checkGlobalIdentityLocal()
}
func (b localBackend) CheckMirrorCredentials(accountKey string) MirrorCredentialCheck {
	return b.a.checkMirrorCredentialsLocal(accountKey)
}
func (b localBackend) CloneRepo(sourceKey, repoKey, root string) {
	b.a.cloneRepoLocal(sourceKey, repoKey, root)
}
func (b localBackend) ConfirmSweep(sourceKey, repoKey string, selection SweepPreviewDTO) SweepDeleteDTO {
	return b.a.localSession.confirmSweepLocal(sourceKey, repoKey, selection)
}
func (b localBackend) CreateNewRepo(accountKey, owner, repoName, description string, private, cloneAfter bool, root string) error {
	return b.a.createNewRepoLocal(accountKey, owner, repoName, description, private, cloneAfter, root)
}
func (b localBackend) CredentialDelete(accountKey string) CredentialSetupResult {
	return b.a.localSession.credentialDeleteLocal(accountKey)
}
func (b localBackend) CredentialRegenerateSSH(accountKey string) CredentialSetupResult {
	return b.a.localSession.credentialRegenerateSSHLocal(accountKey)
}
func (b localBackend) CredentialSSHAgentReport(accountKey string) SSHAgentReportDTO {
	return b.a.localSession.credentialSSHAgentReportLocal(accountKey)
}
func (b localBackend) CredentialSetupGCM(accountKey string) CredentialSetupResult {
	return b.a.localSession.credentialSetupGCMLocal(accountKey)
}
func (b localBackend) CredentialSetupSSH(accountKey string) CredentialSetupResult {
	return b.a.localSession.credentialSetupSSHLocal(accountKey)
}
func (b localBackend) CredentialStoreToken(accountKey, token string) CredentialSetupResult {
	return b.a.localSession.credentialStoreTokenLocal(accountKey, token)
}
func (b localBackend) CredentialVerify(key string) CredentialStatus {
	return b.a.localSession.credentialVerifyLocal(key)
}
func (b localBackend) DeleteAccount(accountKey string, removeFolders bool) ([]string, error) {
	return b.a.localSession.deleteAccountLocal(accountKey, removeFolders)
}
func (b localBackend) DeleteMirrorGroup(key string) error { return b.a.deleteMirrorGroupLocal(key) }
func (b localBackend) DeleteMirrorRepo(mirrorKey, repoKey string) error {
	return b.a.deleteMirrorRepoLocal(mirrorKey, repoKey)
}
func (b localBackend) DeleteRepoFolder(sourceKey, repoKey string) error {
	return b.a.localSession.deleteRepoFolderLocal(sourceKey, repoKey)
}
func (b localBackend) StopTrackingRepo(sourceKey, repoKey string) error {
	return b.a.localSession.stopTrackingRepoLocal(sourceKey, repoKey)
}
func (b localBackend) DiscardAccount(accountKey string) error {
	return b.a.localSession.discardAccountLocal(accountKey)
}
func (b localBackend) Discover(accountKey string) { b.a.discoverLocal(accountKey) }
func (b localBackend) DiscoverMirrors()           { b.a.discoverMirrorsLocal() }
func (b localBackend) DoctorPrecheck(credentialType string) DoctorPrecheckDTO {
	return b.a.doctorPrecheckLocal(credentialType)
}
func (b localBackend) DoctorRun() DoctorReport             { return b.a.doctorRunLocal() }
func (b localBackend) FetchAllRepos() error                { return b.a.localSession.fetchAllReposLocal() }
func (b localBackend) FetchRepo(sourceKey, repoKey string) { b.a.fetchRepoLocal(sourceKey, repoKey) }
func (b localBackend) FixGlobalGCMConfig() error           { return b.a.localSession.fixGlobalGCMConfigLocal() }
func (b localBackend) BeginStatus(passID uint64) error {
	b.a.localSession.requestStatusStream(false, false, passID)
	return nil
}
func (b localBackend) GetAllStatus() []StatusResult { return b.a.localSession.getAllStatusLocal() }
func (b localBackend) GetCheckGlobalGitignore() bool {
	return b.a.localSession.getCheckGlobalGitignoreLocal()
}
func (b localBackend) GetCollapsed() config.CollapsedState { return b.a.getCollapsedLocal() }
func (b localBackend) GetConfig() (ConfigDTO, error)       { return b.a.getConfigLocal() }
func (b localBackend) GetConfigLoadError() string          { return b.a.getConfigLoadErrorLocal() }
func (b localBackend) GetConfigPath() string               { return b.a.localSession.getConfigPathLocal() }
func (b localBackend) GetMirrorStatus(mirrorKey string)    { b.a.getMirrorStatusLocal(mirrorKey) }
func (b localBackend) GetNestedScanDepth() int             { return b.a.localSession.getNestedScanDepthLocal() }
func (b localBackend) GetOS() string                       { return b.a.getOSLocal() }
func (b localBackend) GetPRSettings() PRSettingsDTO        { return b.a.localSession.getPRSettingsLocal() }
func (b localBackend) GetPRsForRepo(sourceKey, repoKey string) PRSummaryDTO {
	return b.a.localSession.getPRsForRepoLocal(sourceKey, repoKey)
}
func (b localBackend) GetPeriodicSync() string { return b.a.getPeriodicSyncLocal() }
func (b localBackend) GetRepoDetail(sourceKey, repoKey string) RepoDetail {
	return b.a.getRepoDetailLocal(sourceKey, repoKey)
}
func (b localBackend) GetStartupSnapshot() (StartupSnapshot, error) {
	return b.a.getStartupSnapshotLocal()
}
func (b localBackend) GetTokenGuide(accountKey string) TokenGuideInfo {
	return b.a.localSession.getTokenGuideLocal(accountKey)
}
func (b localBackend) IgnoreClone(path string, ignore bool) error {
	return b.a.localSession.ignoreCloneLocal(path, ignore)
}
func (b localBackend) InitRoot(folder string) error {
	return b.a.localSession.initRootLocal(folder)
}
func (b localBackend) InstallGlobalGitignore() (gitignore.InstallResult, error) {
	return b.a.localSession.installGlobalGitignoreLocal()
}
func (b localBackend) IsFirstRun() bool { return b.a.localSession.isFirstRunLocal() }
func (b localBackend) IsGlobalGCMConfigNeeded() bool {
	return b.a.localSession.isGlobalGCMConfigNeededLocal()
}
func (b localBackend) ListAccountOrgs(accountKey string) ([]string, error) {
	return b.a.listAccountOrgsLocal(accountKey)
}
func (b localBackend) ListConfigBackups() []ConfigBackupInfo     { return b.a.listConfigBackupsLocal() }
func (b localBackend) ValidateRemotePath(p string) RemotePathDTO { return validateRemotePathLocal(p) }
func (b localBackend) ListRemoteRepos(accountKey string) []DiscoverResult {
	return b.a.listRemoteReposLocal(accountKey)
}
func (b localBackend) ListRoots() []RootDTO { return b.a.localSession.listRootsLocal() }
func (b localBackend) AccountFolder(accountKey string) (string, error) {
	return b.a.accountFolderLocal(accountKey)
}
func (b localBackend) OpenAccountFolder(accountKey string) error {
	return b.a.openAccountFolderLocal(accountKey)
}
func (b localBackend) OpenAccountInAIHarness(accountKey string, command string, args []string) error {
	return b.a.openAccountInAIHarnessLocal(accountKey, command, args)
}
func (b localBackend) OpenAccountInApp(accountKey string, command string) error {
	return b.a.openAccountInAppLocal(accountKey, command)
}
func (b localBackend) OpenAccountInBrowser(accountKey string) (string, error) {
	return b.a.openAccountInBrowserLocal(accountKey)
}
func (b localBackend) OpenAccountProfile(accountKey, profileID string) error {
	return b.a.openAccountProfileLocal(accountKey, profileID)
}
func (b localBackend) OpenRepoInBrowser(sourceKey, repoKey string) (string, error) {
	return b.a.openRepoInBrowserLocal(sourceKey, repoKey)
}
func (b localBackend) PreviewSweep(sourceKey, repoKey string) SweepPreviewDTO {
	return b.a.localSession.previewSweepLocal(sourceKey, repoKey)
}
func (b localBackend) PreviewPullAll() (PullPlanDTO, error) {
	return b.a.localSession.previewPullAllLocal(), nil
}
func (b localBackend) PullAll(run, planID string)         { b.a.pullAllLocal(run, planID) }
func (b localBackend) PullRepo(sourceKey, repoKey string) { b.a.pullRepoLocal(sourceKey, repoKey) }
func (b localBackend) RecommendedGlobalGitignoreBody() string {
	return b.a.localSession.recommendedGlobalGitignoreBodyLocal()
}
func (b localBackend) Reconcile() ReconcileDTO {
	return b.a.localSession.reconcileLocal(b.a.reconcileServices())
}
func (b localBackend) RedetectProfiles() (ConfigDTO, error) { return b.a.redetectProfilesLocal() }
func (b localBackend) RefreshAIHarnesses()                  { b.a.refreshAIHarnessesLocal() }
func (b localBackend) RefreshAllPRs()                       { b.a.localSession.refreshAllPRsLocal() }
func (b localBackend) RefreshStatus()                       { b.a.localSession.refreshStatusLocal() }
func (b localBackend) ReloadConfig() (ConfigDTO, error)     { return b.a.reloadConfigLocal() }
func (b localBackend) RemoveGlobalIdentity() error {
	return b.a.localSession.removeGlobalIdentityLocal()
}
func (b localBackend) RemoveRoot(path string, forget bool) (RemoveRootDTO, error) {
	return b.a.localSession.removeRootLocal(path, forget)
}
func (b localBackend) RenameAccount(oldKey, newKey string) (ops.StepReport, error) {
	return b.a.localSession.renameAccountLocal(oldKey, newKey)
}
func (b localBackend) RepairConfig() ConfigRepairResult { return b.a.repairConfigLocal() }
func (b localBackend) RepoNesting() map[string]string   { return b.a.localSession.repoNestingLocal() }
func (b localBackend) RepoWorkspaceFiles(sourceKey, repoKey string) []string {
	return b.a.localSession.repoWorkspaceFilesLocal(sourceKey, repoKey)
}
func (b localBackend) RestoreFromBackup(backupPath string) ConfigRepairResult {
	return b.a.restoreFromBackupLocal(backupPath)
}
func (b localBackend) ScanFolderForClones(path string) []OrphanRepoDTO {
	return b.a.localSession.scanFolderForClonesLocal(path)
}
func (b localBackend) SetCheckGlobalGitignore(enabled bool) error {
	return b.a.localSession.setCheckGlobalGitignoreLocal(enabled)
}
func (b localBackend) SetCollapsed(state config.CollapsedState) error {
	return b.a.setCollapsedLocal(state)
}
func (b localBackend) SetDefaultRoot(path string) error {
	return b.a.localSession.setDefaultRootLocal(path)
}
func (b localBackend) SetNestedScanDepth(depth int) error {
	return b.a.localSession.setNestedScanDepthLocal(depth)
}
func (b localBackend) SetPRBadgesEnabled(enabled bool) error {
	return b.a.localSession.setPRBadgesEnabledLocal(enabled)
}
func (b localBackend) SetPRIncludeDrafts(enabled bool) error {
	return b.a.localSession.setPRIncludeDraftsLocal(enabled)
}
func (b localBackend) SetPeriodicSync(interval string) error {
	return b.a.setPeriodicSyncLocal(interval)
}
func (b localBackend) SetRepoContainer(sourceKey, repoKey string, container bool) error {
	return b.a.localSession.setRepoContainerLocal(sourceKey, repoKey, container)
}
func (b localBackend) SetRepoWorkspace(sourceKey, repoKey, file string) error {
	return b.a.localSession.setRepoWorkspaceLocal(sourceKey, repoKey, file)
}
func (b localBackend) SetupMirrorRepo(mirrorKey, repoKey string) {
	b.a.setupMirrorRepoLocal(mirrorKey, repoKey)
}
func (b localBackend) SuggestAccountKey(provider, username string) string {
	return b.a.localSession.suggestAccountKeyLocal(provider, username)
}
func (b localBackend) SyncAIHarnesses() bool { return b.a.localSession.syncAIHarnessesLocal() }
func (b localBackend) UpdateAccount(req UpdateAccountRequest) error {
	return b.a.localSession.updateAccountLocal(req)
}

// be returns the installed Backend, or the local one when none is set, so
// an App built as a bare struct (tests) keeps working.
func (a *App) be() Backend {
	if a.backend == nil {
		return localBackend{a}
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
	return localBackend{a}
}

func (b localBackend) GetIdentityProof(source, repo string) (IdentityProofDTO, error) {
	return b.a.localSession.getIdentityProofLocal(source, repo), nil
}

func (b localBackend) RepairRepoIdentity(source, repo string) error {
	return b.a.localSession.repairRepoIdentityLocal(source, repo)
}
