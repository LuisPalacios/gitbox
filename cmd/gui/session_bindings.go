package main

import (
	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/gitignore"
	"github.com/LuisPalacios/gitbox/pkg/identity"
	"github.com/LuisPalacios/gitbox/pkg/ops"
)

// The default session's bindings (#378): each REMOTE and MIXED binding of
// *App runs its body on the per-session API of the default session, the one
// the process was launched for (session_api.go). The signatures match the
// sessionAPI methods one for one (TestSessionAPIMatchesTheBindings), so the
// frontend's typed wrappers of SessionCall reuse the generated types.

func (a *App) AccountDeletionImpact(accountKey string) AccountDeletionImpactDTO {
	return a.defaultAPI().AccountDeletionImpact(accountKey)
}

func (a *App) AccountRenamePlan(oldKey, newKey string) (AccountRenamePlanDTO, error) {
	return a.defaultAPI().AccountRenamePlan(oldKey, newKey)
}

func (a *App) AccountCheck(accountKey string) (AccountCheckDTO, error) {
	return a.defaultAPI().AccountCheck(accountKey)
}

func (a *App) CloneTidyPlan(accountKey string, repos []string) ([]CloneTidyDTO, error) {
	return a.defaultAPI().CloneTidyPlan(accountKey, repos)
}

func (a *App) TidyClones(accountKey string, repos []string) ([]ops.CloneTidyResult, error) {
	return a.defaultAPI().TidyClones(accountKey, repos)
}

func (a *App) AcknowledgeConfigError() { a.defaultAPI().AcknowledgeConfigError() }

func (a *App) AddAccount(req AddAccountRequest) error { return a.defaultAPI().AddAccount(req) }

func (a *App) AddDiscoveredRepos(key string, repoNames []string) error {
	return a.defaultAPI().AddDiscoveredRepos(key, repoNames)
}

func (a *App) AddRoot(path string) error { return a.defaultAPI().AddRoot(path) }

func (a *App) AdoptClones(reqs []AdoptRequestDTO) ReconcileDTO {
	return a.defaultAPI().AdoptClones(reqs)
}

func (a *App) AdoptFirstProject(account, repo, path string) (bool, error) {
	return a.defaultAPI().AdoptFirstProject(account, repo, path)
}

func (a *App) BeginStatus(passID uint64) error { return a.defaultAPI().BeginStatus(passID) }

func (a *App) ChangeCredentialType(accountKey, newType, token string) (ops.StepReport, error) {
	return a.defaultAPI().ChangeCredentialType(accountKey, newType, token)
}

func (a *App) CheckGlobalGCMConfig() credential.GlobalGCMConfigStatus {
	return a.defaultAPI().CheckGlobalGCMConfig()
}

func (a *App) CheckGlobalGitignore() (gitignore.Status, error) {
	return a.defaultAPI().CheckGlobalGitignore()
}

func (a *App) CheckGlobalIdentity() identity.GlobalIdentityStatus {
	return a.defaultAPI().CheckGlobalIdentity()
}

func (a *App) CloneRepo(sourceKey, repoKey, root string) {
	a.defaultAPI().CloneRepo(sourceKey, repoKey, root)
}

func (a *App) ConfirmSweep(sourceKey, repoKey string, selection SweepPreviewDTO) SweepDeleteDTO {
	return a.defaultAPI().ConfirmSweep(sourceKey, repoKey, selection)
}

func (a *App) CreateNewRepo(accountKey, owner, repoName, description string, private, cloneAfter bool, root string) error {
	return a.defaultAPI().CreateNewRepo(accountKey, owner, repoName, description, private, cloneAfter, root)
}

func (a *App) CredentialDelete(accountKey string) CredentialSetupResult {
	return a.defaultAPI().CredentialDelete(accountKey)
}

func (a *App) CredentialRegenerateSSH(accountKey string) CredentialSetupResult {
	return a.defaultAPI().CredentialRegenerateSSH(accountKey)
}

func (a *App) CredentialSSHAgentReport(accountKey string) SSHAgentReportDTO {
	return a.defaultAPI().CredentialSSHAgentReport(accountKey)
}

func (a *App) CredentialSetupGCM(accountKey string) CredentialSetupResult {
	return a.defaultAPI().CredentialSetupGCM(accountKey)
}

func (a *App) CredentialSetupSSH(accountKey string) CredentialSetupResult {
	return a.defaultAPI().CredentialSetupSSH(accountKey)
}

func (a *App) CredentialStoreToken(accountKey, token string) CredentialSetupResult {
	return a.defaultAPI().CredentialStoreToken(accountKey, token)
}

func (a *App) CredentialVerify(key string) CredentialStatus {
	return a.defaultAPI().CredentialVerify(key)
}

func (a *App) DeleteAccount(accountKey string, removeFolders bool) ([]string, error) {
	return a.defaultAPI().DeleteAccount(accountKey, removeFolders)
}

func (a *App) DeleteRepoFolder(sourceKey, repoKey string) error {
	return a.defaultAPI().DeleteRepoFolder(sourceKey, repoKey)
}

func (a *App) DiscardAccount(accountKey string) error {
	return a.defaultAPI().DiscardAccount(accountKey)
}

func (a *App) Discover(accountKey string) { a.defaultAPI().Discover(accountKey) }

func (a *App) DoctorPrecheck(credentialType string) DoctorPrecheckDTO {
	return a.defaultAPI().DoctorPrecheck(credentialType)
}

func (a *App) DoctorRun() DoctorReport { return a.defaultAPI().DoctorRun() }

func (a *App) FetchRepo(sourceKey, repoKey string) { a.defaultAPI().FetchRepo(sourceKey, repoKey) }

func (a *App) FixGlobalGCMConfig() error { return a.defaultAPI().FixGlobalGCMConfig() }

func (a *App) GetAllStatus() []StatusResult { return a.defaultAPI().GetAllStatus() }

func (a *App) GetCheckGlobalGitignore() bool { return a.defaultAPI().GetCheckGlobalGitignore() }

func (a *App) GetConfig() (ConfigDTO, error) { return a.defaultAPI().GetConfig() }

func (a *App) GetConfigLoadError() string { return a.defaultAPI().GetConfigLoadError() }

func (a *App) GetConfigPath() string { return a.defaultAPI().GetConfigPath() }

func (a *App) GetIdentityProof(source, repo string) (IdentityProofDTO, error) {
	return a.defaultAPI().GetIdentityProof(source, repo)
}

func (a *App) GetNestedScanDepth() int { return a.defaultAPI().GetNestedScanDepth() }

func (a *App) GetOS() string { return a.defaultAPI().GetOS() }

func (a *App) GetPRSettings() PRSettingsDTO { return a.defaultAPI().GetPRSettings() }

func (a *App) GetRepoDetail(sourceKey, repoKey string) RepoDetail {
	return a.defaultAPI().GetRepoDetail(sourceKey, repoKey)
}

func (a *App) GetRepoGraph(sourceKey, repoKey string, skip int, unsaved bool) RepoGraphDTO {
	return a.defaultAPI().GetRepoGraph(sourceKey, repoKey, skip, unsaved)
}

func (a *App) GetCommitDetail(sourceKey, repoKey, hash string) CommitDetailDTO {
	return a.defaultAPI().GetCommitDetail(sourceKey, repoKey, hash)
}

func (a *App) GetGraphActions(sourceKey, repoKey, kind, name, hash string) GraphActionsDTO {
	return a.defaultAPI().GetGraphActions(sourceKey, repoKey, kind, name, hash)
}

func (a *App) SwitchBranch(sourceKey, repoKey, branch string, remote bool) (SwitchResultDTO, error) {
	return a.defaultAPI().SwitchBranch(sourceKey, repoKey, branch, remote)
}

func (a *App) GetStartupSnapshot() (StartupSnapshot, error) {
	return a.defaultAPI().GetStartupSnapshot()
}

func (a *App) GetTokenGuide(accountKey string) TokenGuideInfo {
	return a.defaultAPI().GetTokenGuide(accountKey)
}

func (a *App) IgnoreClone(path string, ignore bool) error {
	return a.defaultAPI().IgnoreClone(path, ignore)
}

func (a *App) InitRoot(folder string) error { return a.defaultAPI().InitRoot(folder) }

func (a *App) InstallGlobalGitignore() (gitignore.InstallResult, error) {
	return a.defaultAPI().InstallGlobalGitignore()
}

func (a *App) IsFirstRun() bool { return a.defaultAPI().IsFirstRun() }

func (a *App) IsGlobalGCMConfigNeeded() bool { return a.defaultAPI().IsGlobalGCMConfigNeeded() }

func (a *App) ListAccountOrgs(accountKey string) ([]string, error) {
	return a.defaultAPI().ListAccountOrgs(accountKey)
}

func (a *App) ListConfigBackups() []ConfigBackupInfo { return a.defaultAPI().ListConfigBackups() }

func (a *App) ListRoots() []RootDTO { return a.defaultAPI().ListRoots() }

func (a *App) OpenAccountFolder(accountKey string) error {
	return a.defaultAPI().OpenAccountFolder(accountKey)
}

func (a *App) OpenAccountInAIHarness(accountKey string, command string, args []string) error {
	return a.defaultAPI().OpenAccountInAIHarness(accountKey, command, args)
}

func (a *App) OpenAccountInApp(accountKey string, command string) error {
	return a.defaultAPI().OpenAccountInApp(accountKey, command)
}

func (a *App) OpenAccountInBrowser(accountKey string, confirmed bool) (ExternalOpenDTO, error) {
	return a.defaultAPI().OpenAccountInBrowser(accountKey, confirmed)
}

func (a *App) OpenAccountProfile(accountKey, profileID string) error {
	return a.defaultAPI().OpenAccountProfile(accountKey, profileID)
}

func (a *App) OpenRepoInBrowser(sourceKey, repoKey string, confirmed bool) (ExternalOpenDTO, error) {
	return a.defaultAPI().OpenRepoInBrowser(sourceKey, repoKey, confirmed)
}

func (a *App) PreviewClonePath(source, repo string) (string, error) {
	return a.defaultAPI().PreviewClonePath(source, repo)
}

func (a *App) PreviewPullAll(account string) (PullPlanDTO, error) {
	return a.defaultAPI().PreviewPullAll(account)
}

func (a *App) PreviewRoot(path string) (OnboardingRootPreviewDTO, error) {
	return a.defaultAPI().PreviewRoot(path)
}

func (a *App) PreviewSweep(sourceKey, repoKey string) SweepPreviewDTO {
	return a.defaultAPI().PreviewSweep(sourceKey, repoKey)
}

func (a *App) PullAll(run, planID, account string) { a.defaultAPI().PullAll(run, planID, account) }

func (a *App) PullRepo(sourceKey, repoKey string) { a.defaultAPI().PullRepo(sourceKey, repoKey) }

func (a *App) Reconcile() ReconcileDTO { return a.defaultAPI().Reconcile() }

func (a *App) RedetectProfiles() (ConfigDTO, error) { return a.defaultAPI().RedetectProfiles() }

func (a *App) RefreshAIHarnesses() { a.defaultAPI().RefreshAIHarnesses() }

func (a *App) RefreshStatus() { a.defaultAPI().RefreshStatus() }

func (a *App) ReloadConfig() (ConfigDTO, error) { return a.defaultAPI().ReloadConfig() }

func (a *App) RemoveGlobalIdentity() error { return a.defaultAPI().RemoveGlobalIdentity() }

func (a *App) RemoveRoot(path string, forget bool) (RemoveRootDTO, error) {
	return a.defaultAPI().RemoveRoot(path, forget)
}

func (a *App) RenameAccount(oldKey, newKey string) (ops.StepReport, error) {
	return a.defaultAPI().RenameAccount(oldKey, newKey)
}

func (a *App) RepairConfig() ConfigRepairResult { return a.defaultAPI().RepairConfig() }

func (a *App) RepairRepoIdentity(source, repo string) error {
	return a.defaultAPI().RepairRepoIdentity(source, repo)
}

func (a *App) GetCommitPlan(source, repo string) CommitPlanDTO {
	return a.defaultAPI().GetCommitPlan(source, repo)
}

func (a *App) CommitChanges(source, repo, message string, paths []string, expectedHead string) (CommitResultDTO, error) {
	return a.defaultAPI().CommitChanges(source, repo, message, paths, expectedHead)
}

func (a *App) PushBranch(source, repo string, setUpstream bool) (PushResultDTO, error) {
	return a.defaultAPI().PushBranch(source, repo, setUpstream)
}

func (a *App) RepoNesting() map[string]string { return a.defaultAPI().RepoNesting() }

func (a *App) RepoWorkspaceFiles(sourceKey, repoKey string) []string {
	return a.defaultAPI().RepoWorkspaceFiles(sourceKey, repoKey)
}

func (a *App) RestoreFromBackup(backupPath string) ConfigRepairResult {
	return a.defaultAPI().RestoreFromBackup(backupPath)
}

func (a *App) ScanFolderForClones(path string) []OrphanRepoDTO {
	return a.defaultAPI().ScanFolderForClones(path)
}

func (a *App) SetCheckGlobalGitignore(enabled bool) error {
	return a.defaultAPI().SetCheckGlobalGitignore(enabled)
}

func (a *App) SetCollapsed(state config.CollapsedState) error {
	return a.defaultAPI().SetCollapsed(state)
}

func (a *App) SetDefaultRoot(path string) error { return a.defaultAPI().SetDefaultRoot(path) }

func (a *App) SetNestedScanDepth(depth int) error { return a.defaultAPI().SetNestedScanDepth(depth) }

func (a *App) SetPRBadgesEnabled(enabled bool) error {
	return a.defaultAPI().SetPRBadgesEnabled(enabled)
}

func (a *App) SetPRIncludeDrafts(enabled bool) error {
	return a.defaultAPI().SetPRIncludeDrafts(enabled)
}

func (a *App) SetRepoContainer(sourceKey, repoKey string, container bool) error {
	return a.defaultAPI().SetRepoContainer(sourceKey, repoKey, container)
}

func (a *App) SetRepoWorkspace(sourceKey, repoKey, file string) error {
	return a.defaultAPI().SetRepoWorkspace(sourceKey, repoKey, file)
}

func (a *App) StopTrackingRepo(sourceKey, repoKey string) error {
	return a.defaultAPI().StopTrackingRepo(sourceKey, repoKey)
}

func (a *App) SuggestAccountKey(provider, username string) string {
	return a.defaultAPI().SuggestAccountKey(provider, username)
}

func (a *App) UpdateAccount(req UpdateAccountRequest) error { return a.defaultAPI().UpdateAccount(req) }

func (a *App) ValidateRemotePath(p string) RemotePathDTO { return a.defaultAPI().ValidateRemotePath(p) }
