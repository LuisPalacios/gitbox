// Package config handles loading, saving, and migrating gitbox configuration files.
package config

// CurrentVersion is the config schema version this build reads and writes.
// v6 dropped the mirrors section with the Mirrors feature. v5 dropped the workspaces cache: a container clone now records its own
// .code-workspace file in repo.workspace. v4 replaced global.folder + global.extra_folders with the global.roots
// list and added source.root and repo.root (issue #149). v3 introduced
// read-only workspaces (discovered cache only), nested-scan depth and the
// repo container flag. v2 to v5 files migrate on load (see decode).
const CurrentVersion = 6

// Config represents the top-level gitbox configuration (v6 format).
type Config struct {
	Schema   string             `json:"$schema,omitempty"`
	Version  int                `json:"version"`
	Global   GlobalConfig       `json:"global"`
	Accounts map[string]Account `json:"accounts"`
	Sources  map[string]Source  `json:"sources"`

	// SourceOrder preserves the JSON key order for deterministic iteration.
	SourceOrder []string `json:"-"`
}

// OrderedSourceKeys returns source keys in JSON order (falling back to map order).
func (c *Config) OrderedSourceKeys() []string {
	if len(c.SourceOrder) > 0 {
		return c.SourceOrder
	}
	keys := make([]string, 0, len(c.Sources))
	for k := range c.Sources {
		keys = append(keys, k)
	}
	return keys
}

// GlobalConfig holds global settings.
type GlobalConfig struct {
	// Roots are the folders gitbox clones into and scans for clones and
	// VSCode .code-workspace files, in display order; the first is the
	// default. A clone lives at <root>/<source>/<org>/<repo>. See roots.go.
	Roots []string `json:"roots"`
	// NestedScanDepth is how many directory levels gitbox descends below a
	// container repo (Repo.Container) when discovering nested clones. Zero/unset
	// means the default — see NestedScanDepthOrDefault. 1 = immediate children.
	NestedScanDepth int `json:"nested_scan_depth,omitempty"`
	// IgnoredClones are absolute paths of clones found under a root that I
	// chose not to track; reconcile never adopts or lists them as unmatched.
	IgnoredClones []string `json:"ignored_clones,omitempty"`

	Language     string       `json:"language,omitempty"`
	PeriodicSync string       `json:"periodic_sync,omitempty"`
	Window       *WindowState `json:"window,omitempty"`
	// ShowPullPlan is whether Pull all shows its plan first; nil means off.
	// The retired ui_mode key of Simple mode is read and dropped (#473,
	// extensions.go).
	ShowPullPlan *bool `json:"show_pull_plan,omitempty"`
	// Theme is the GUI colour theme: "light" or "dark". Empty follows the
	// operating system.
	Theme string `json:"theme,omitempty"`
	// Collapsed records which account groups and parent clones are folded in
	// the GUI's full view. Absent means everything is expanded. Save prunes
	// keys that no longer exist — see PruneCollapsed.
	Collapsed       *CollapsedState  `json:"collapsed,omitempty"`
	CredentialSSH   *SSHGlobal       `json:"credential_ssh,omitempty"`
	CredentialGCM   *GCMGlobal       `json:"credential_gcm,omitempty"`
	CredentialToken *TokenGlobal     `json:"credential_token,omitempty"`
	Editors         []EditorEntry    `json:"editors,omitempty"`
	AIHarnesses     []AIHarnessEntry `json:"ai_harnesses,omitempty"`

	// Terminals (legacy v2.0) is the flat (terminal-app + shell) list. It is
	// read only so MigrateLegacyTerminals can convert old configs into
	// TerminalApps + Shells + TerminalProfiles on load; the migration
	// empties it, so omitempty keeps the key out of every save.
	Terminals []TerminalEntry `json:"terminals,omitempty"`

	// TerminalApps is the list of terminal applications detected on the host
	// (Windows Terminal, WezTerm, iTerm, gnome-terminal, …) — apps only, no
	// shell coupling. See pkg/terminals/catalog.go for the seed
	// table; entries are merged with detection on each SyncProfiles run.
	TerminalApps []TerminalApp `json:"terminal_apps,omitempty"`
	// Shells is the list of command-line interpreters available on the host
	// (cmd, pwsh, git-bash, per-distro WSL, bash, zsh, fish, …). See
	// pkg/terminals/catalog.go for the seed table.
	Shells []ShellEntry `json:"shells,omitempty"`
	// TerminalProfiles pairs a TerminalApp with a Shell into a launchable
	// "Open in <terminal> + <shell>" entry. Profiles are what the GUI
	// LauncherMenu renders.
	TerminalProfiles []TerminalProfile `json:"terminal_profiles,omitempty"`

	// PRBadges controls whether PR / review indicators are fetched and shown
	// on clone rows. Pointer semantics so an absent field defaults to true.
	PRBadgesEnabled *bool `json:"pr_badges_enabled,omitempty"`
	// PRIncludeDrafts controls whether draft PRs count in the "my PRs" badge.
	// Pointer semantics so an absent field defaults to true.
	PRIncludeDrafts *bool `json:"pr_include_drafts,omitempty"`
	// CheckGlobalGitignore gates the automatic startup check for the
	// recommended ~/.gitignore_global heal. The explicit GUI install button
	// always runs regardless.
	// Pointer semantics so an absent field defaults to true — existing
	// configs and fresh installs both opt in by default.
	CheckGlobalGitignore *bool `json:"check_global_gitignore,omitempty"`

	// Remotes are this machine's remote hosts (#233), a client preference:
	// see ClientPrefs in prefs.go. Remote mode is always on (#336); the
	// retired experimental_remote key is read and dropped (extensions.go).
	Remotes []RemoteEntry `json:"remotes,omitempty"`
	// RemoteTint is the color that tints the band and the sidebar of
	// remote windows (#331), one of RemoteTintPresets; empty means the
	// default blue. A client preference.
	RemoteTint string `json:"remote_tint,omitempty"`
	// Local holds the preferences of this machine's own session (#385);
	// each unset value falls back to the general key. A client preference:
	// see SessionPrefs in prefs.go.
	Local *SessionPrefs `json:"local,omitempty"`
	// SessionView selects tabs (the default) or a pill to switch sessions
	// in the main window. SessionViewOf resolves this client preference.
	SessionView string `json:"session_view,omitempty"`
	// CloneLayout is where an opened clone shows (#547): beside the list
	// (split, the default), on its own page over the list, or under its
	// row. CloneLayoutOf resolves this client preference.
	CloneLayout string `json:"clone_layout,omitempty"`
	// CloneSplit is the list's share of the width in the split layout
	// (#570); 0 means the default 42 %. CloneSplitOf resolves this client
	// preference.
	CloneSplit float64 `json:"clone_split,omitempty"`
	// HistoryDetail is where the History shows a version's detail and how
	// big it is (#574). HistoryDetailOf resolves this client preference.
	HistoryDetail *HistoryDetail `json:"history_detail,omitempty"`
	// OpenSessions are the host sessions the main window had open when it
	// last quit (#523), which the next launch reopens. A client preference:
	// see OpenSessions in prefs.go.
	OpenSessions *OpenSessions `json:"open_sessions,omitempty"`

	extra extraJSON
}

// DefaultNestedScanDepth is the depth gitbox descends below a container repo
// when NestedScanDepth is unset. 1 means only the container's immediate child
// directories are inspected for nested clones.
const DefaultNestedScanDepth = 1

// NestedScanDepthOrDefault returns the configured nested-scan depth, or
// DefaultNestedScanDepth when unset (zero) or negative. It never mutates the
// config so an unset value stays omitted from the persisted JSON.
func (g GlobalConfig) NestedScanDepthOrDefault() int {
	if g.NestedScanDepth <= 0 {
		return DefaultNestedScanDepth
	}
	return g.NestedScanDepth
}

// PRBadgesOn reports whether PR badges are enabled, defaulting to true when unset.
func (g GlobalConfig) PRBadgesOn() bool {
	if g.PRBadgesEnabled == nil {
		return true
	}
	return *g.PRBadgesEnabled
}

// PRDraftsIncluded reports whether draft PRs should be counted, defaulting to true when unset.
func (g GlobalConfig) PRDraftsIncluded() bool {
	if g.PRIncludeDrafts == nil {
		return true
	}
	return *g.PRIncludeDrafts
}

// ShouldCheckGlobalGitignore reports whether the automatic startup check
// of ~/.gitignore_global is enabled. Returns true when unset so existing
// configs and fresh installs both opt in by default. Use this accessor
// instead of dereferencing the pointer directly.
func (g GlobalConfig) ShouldCheckGlobalGitignore() bool {
	if g.CheckGlobalGitignore == nil {
		return true
	}
	return *g.CheckGlobalGitignore
}

// EditorEntry defines a user-configured code editor for opening repositories.
type EditorEntry struct {
	Name    string `json:"name"`
	Command string `json:"command"`
}

// TerminalEntry defines a user-configured terminal emulator for opening a
// shell in a repository folder. Args uses the literal token "{path}" as a
// placeholder for the repo path; if no token is present, the path is appended
// as the final argument. Args is required here (unlike EditorEntry) because
// terminal launchers differ wildly across platforms.
//
// The literal token "{command}" is additionally supported to mark where an AI
// harness's argv should be spliced; see AIHarnessEntry for the launch model.
// For terminal-only launches the token expands to zero items (safe no-op),
// and for harness launches the token is replaced by the harness argv.
type TerminalEntry struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// TerminalApp defines a terminal emulator application — Windows Terminal,
// WezTerm, iTerm, gnome-terminal, … — independent of the shell it hosts.
// ArgsTemplate is the per-app argv template into which a shell command and
// the repo path are spliced at launch time. Supported tokens:
//
//	{path}          — repo working directory
//	{shell_command} — the shell binary path (omitted from argv when empty)
//	{shell_args}    — the shell's flag list (expands to zero items when empty)
//	{command}       — kept for AI-harness integration (legacy semantics)
//
// Examples:
//
//	wt:        ["-d", "{path}", "{shell_command}", "{shell_args}"]
//	wezterm:   ["start", "--cwd", "{path}", "--", "{shell_command}", "{shell_args}"]
//	gnome-t:   ["--working-directory={path}", "--", "{shell_command}", "{shell_args}"]
//	open -a:   ["-a", "Terminal"]   // shell tokens absent → terminal default shell
type TerminalApp struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Command      string   `json:"command"`
	ArgsTemplate []string `json:"args_template,omitempty"`
}

// ShellEntry defines a command-line interpreter the host can launch — cmd,
// pwsh, git-bash, per-distro WSL (`wsl.exe -d <name>`), bash, zsh, fish.
// Args holds optional flags (e.g. ["-l"] for login shells, ["-d", "Ubuntu-24.04"]
// for WSL). Standalone shell launches (no terminal app) use this entry's
// Command + Args directly.
type ShellEntry struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// TerminalProfile pairs a TerminalApp with a Shell into a single launchable
// menu entry — "Open in Windows Terminal + PowerShell 7", "Open in WezTerm
// + Ubuntu 24.04", etc. The default Profile is the primary action of the
// per-row launcher; preferred Profiles populate the "Profiles ▸" submenu.
//
// Source records where the Profile came from:
//
//	"detected"          — auto-composed (terminal × shell)
//	"wt-profile"        — discovered from Windows Terminal settings.json
//	"wezterm-launchmenu"— discovered from wezterm.lua launch_menu
//	"migrated"          — converted from a legacy v2.0 TerminalEntry
//	"user"              — created or edited by the user
//
// User-created profiles can be deleted; detected profiles can be hidden but
// not deleted (a re-sync would just bring them back).
type TerminalProfile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TerminalID string `json:"terminal"`
	ShellID    string `json:"shell,omitempty"`
	// Args, when non-empty, replaces the TerminalApp's ArgsTemplate at launch
	// time. Used for "native-profile" terminals (Windows Terminal --profile,
	// iTerm --profile) where the terminal handles shell selection itself, and
	// for legacy v2.0 entries that carry their own argv. The {path} token is
	// still resolved; {shell_command} / {shell_args} expand to zero items
	// when ShellID is empty.
	Args      []string `json:"args,omitempty"`
	Default   bool     `json:"default,omitempty"`
	Preferred bool     `json:"preferred,omitempty"`
	Hidden    bool     `json:"hidden,omitempty"`
	Source    string   `json:"source,omitempty"`
}

// AIHarnessEntry defines a user-configured AI CLI harness (e.g. claude,
// codex, agy, aider, cursor-agent, opencode). AI harnesses are CLI-only
// and must run inside a terminal — at launch time gitbox opens the default
// Terminal Profile in the target folder and runs the harness inside that
// profile's shell (pkg/terminals.ResolveLaunch). Most harnesses need no
// extra flags; Args is usually empty.
//
// Source records where the entry came from, mirroring TerminalProfile:
//
//	"detected" — auto-added by the harness sync from the embedded catalog
//	"user"     — hand-written by the user (not a catalog row, or a catalog
//	             row whose command the user pointed somewhere else)
//
// An empty Source is a pre-#81 entry; the next sync classifies it.
//
// Missing is set by the sync when the entry's binary can no longer be
// found on the host. Missing entries are hidden from menus but kept in
// config so a reinstall restores the user's Args without editing anything.
// The sync is the only writer of Missing; it never deletes entries.
//
// Default and Hidden are the user's choices, mirroring TerminalProfile.
// Default marks the quick AI tool of every clone and worktree row and the
// launcher's primary entry; at most one entry carries it and none is valid
// (the first visible installed entry is used then). Hidden keeps the entry
// in config but leaves it out of rows and menus. The sync never writes
// either flag, so both survive re-detection, reinstalls and missing tools.
//
// Kind tells a command-line tool from an AI desktop app (#611). Absent means
// a command-line tool, so configs written before desktop apps existed load
// and save unchanged; AIHarnessKindDesktop marks an app the sync found from
// the catalog's desktop table. A desktop entry's Command holds where the
// app was found (a Windows package family name, a macOS bundle path or a
// Linux .desktop file) for display only: launch data comes from the
// catalog row with the entry's Name, never from this file.
type AIHarnessEntry struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Source  string   `json:"source,omitempty"`
	Missing bool     `json:"missing,omitempty"`
	Default bool     `json:"default,omitempty"`
	Hidden  bool     `json:"hidden,omitempty"`
	Kind    string   `json:"kind,omitempty"`
}

// AIHarnessKindDesktop is the Kind of an AI desktop app entry.
const AIHarnessKindDesktop = "desktop"

// WindowState stores the GUI window position and size for session persistence.
type WindowState struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// TokenGlobal holds global token/PAT credential settings.
// Presence indicates the platform supports token auth; fields are for future use.
type TokenGlobal struct{}

// SSHGlobal holds global SSH credential management settings.
type SSHGlobal struct {
	SSHFolder string `json:"ssh_folder,omitempty"`
}

// GCMGlobal holds global Git Credential Manager settings.
type GCMGlobal struct {
	Helper          string `json:"helper,omitempty"`
	CredentialStore string `json:"credential_store,omitempty"`
}

// Account represents a Git provider account — WHO you are on a server.
// The map key in Config.Accounts is the human-friendly account ID,
// also used as the default first-level clone folder name.
type Account struct {
	Provider              string                `json:"provider"`
	URL                   string                `json:"url"`
	Username              string                `json:"username"`
	Name                  string                `json:"name"`
	Email                 string                `json:"email"`
	DefaultCredentialType string                `json:"default_credential_type,omitempty"`
	SSH                   *SSHConfig            `json:"ssh,omitempty"`
	GCM                   *GCMConfig            `json:"gcm,omitempty"`
	CredentialTransition  *CredentialTransition `json:"credential_transition,omitempty"`
	// FetchConcurrency is how many fetches may run at once against the
	// account's server; 0 (absent) keeps gitbox's default. Accounts on the
	// same server share its slots, and the smallest setting among them wins.
	FetchConcurrency int `json:"fetch_concurrency,omitempty"`
	// HarnessProfiles maps an AI harness of the catalog, by its primary
	// command (claude, codex, …), to an absolute folder on this machine.
	// A launch of that harness from the account's clones sets the harness's
	// config folder variable (CLAUDE_CONFIG_DIR, CODEX_HOME, …) to it
	// (#520). Folder paths only, never a secret; absent keeps the harness's
	// own default. Fleet recipes never carry it.
	HarnessProfiles map[string]string `json:"harness_profiles,omitempty"`

	extra extraJSON
}

// CredentialTransition keeps the cleanup intent after the desired account
// state is saved. It contains only artifact identifiers, never credentials.
type CredentialTransition struct {
	RenameTo     string `json:"rename_to,omitempty"`
	PreviousKey  string `json:"previous_key,omitempty"`
	PreviousType string `json:"previous_type,omitempty"`
	StagedID     string `json:"staged_id,omitempty"`
	ManagedSSH   bool   `json:"managed_ssh,omitempty"`
}

// SSHConfig holds SSH authentication settings for an account.
type SSHConfig struct {
	Host     string `json:"host,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	KeyType  string `json:"key_type,omitempty"`
}

// GCMConfig holds Git Credential Manager settings for an account.
type GCMConfig struct {
	Provider    string `json:"provider,omitempty"`
	UseHTTPPath bool   `json:"useHttpPath"`
}

// Source represents WHAT you clone — references an account, contains repos.
// The map key is the source ID. The clone folder defaults to the source key
// unless overridden by the Folder field.
type Source struct {
	Account string `json:"account"`
	Folder  string `json:"folder,omitempty"`
	// Root is the root this source clones into, remembered from the last
	// clone. Empty means the default root (Global.Roots[0]).
	Root  string          `json:"root,omitempty"`
	Repos map[string]Repo `json:"repos"`

	// RepoOrder preserves the JSON key order for deterministic iteration.
	RepoOrder []string `json:"-"`

	extra extraJSON
}

// OrderedRepoKeys returns repo keys in JSON order (falling back to map order).
func (s *Source) OrderedRepoKeys() []string {
	if len(s.RepoOrder) > 0 {
		return s.RepoOrder
	}
	keys := make([]string, 0, len(s.Repos))
	for k := range s.Repos {
		keys = append(keys, k)
	}
	return keys
}

// EffectiveFolder returns the clone folder for this source.
// If Folder is set, use it. Otherwise, use the source key (passed as argument).
func (s *Source) EffectiveFolder(sourceKey string) string {
	if s.Folder != "" {
		return s.Folder
	}
	return sourceKey
}

// Repo represents a single repository configuration.
// Repo names use "org/repo" format — the org part becomes the second-level folder.
type Repo struct {
	FetchAllRemotes bool   `json:"fetch_all_remotes,omitempty"`
	CredentialType  string `json:"credential_type,omitempty"`
	Name            string `json:"name,omitempty"`
	Email           string `json:"email,omitempty"`
	IdFolder        string `json:"id_folder,omitempty"`    // overrides 2nd level dir (org). Default: part before / in repo key.
	CloneFolder     string `json:"clone_folder,omitempty"` // overrides 3rd level dir (clone name). If absolute (/ ~ ../), replaces entire path.
	// Root is set only when this clone lives in a root other than its
	// source's; empty means the source's root.
	Root string `json:"root,omitempty"`
	// Container marks this clone as a multi-repo parent: gitbox descends into
	// its working tree (up to Global.NestedScanDepth) to discover and onboard
	// nested clones cloned there by the user's own tooling.
	Container bool `json:"container,omitempty"`
	// Workspace is the .code-workspace file, relative to the clone root, that
	// a container opens with. pkg/workspace.Sync keeps it in step with disk.
	Workspace string `json:"workspace,omitempty"`
	// WorkspacePreferred is the file I picked among several. Sync uses it
	// whenever it is at the root and remembers it while it is missing.
	WorkspacePreferred string `json:"workspace_preferred,omitempty"`

	extra extraJSON
}

// EffectiveCredentialType returns the credential type for this repo.
// If set on the repo, use it. Otherwise, inherit from the account default.
func (r *Repo) EffectiveCredentialType(acct *Account) string {
	if r.CredentialType != "" {
		return r.CredentialType
	}
	if acct != nil {
		return acct.DefaultCredentialType
	}
	return ""
}

// GetAccount resolves the account for a source. Returns nil if not found.
func (c *Config) GetAccount(sourceName string) *Account {
	src, ok := c.Sources[sourceName]
	if !ok {
		return nil
	}
	acct, ok := c.Accounts[src.Account]
	if !ok {
		return nil
	}
	return &acct
}
