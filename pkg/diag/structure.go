package diag

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// Structure is the configuration as someone helping from a report needs it
// (#475): every account, source, clone, root, host and mirror as a
// placeholder (account-1, repo-1, root-1, host-1) with its provider,
// credential type, flags and status, and the global settings whose values
// identify no one. Placeholders are ordinals within one file, never derived
// from the names they replace, so they cannot be reversed.
type Structure struct {
	Accounts []AccountInfo `json:"accounts"`
	Hosts    []HostInfo    `json:"hosts"`
	Sources  []SourceInfo  `json:"sources"`
	Clones   []CloneInfo   `json:"clones"`
	Roots    []RootInfo    `json:"roots"`
	Mirrors  []MirrorInfo  `json:"mirrors"`
	Global   GlobalInfo    `json:"global"`
}

type AccountInfo struct {
	ID               string `json:"id"`
	Provider         string `json:"provider"`
	Host             string `json:"host"`
	CredentialType   string `json:"credentialType,omitempty"`
	SSHKeyType       string `json:"sshKeyType,omitempty"`
	GCMProvider      string `json:"gcmProvider,omitempty"`
	GCMUseHTTPPath   bool   `json:"gcmUseHttpPath,omitempty"`
	FetchConcurrency int    `json:"fetchConcurrency,omitempty"`
	// HasIdentity is whether the account carries a Git author name and
	// email; CredentialTransition whether a credential change is pending.
	HasIdentity          bool   `json:"hasIdentity"`
	CredentialTransition bool   `json:"credentialTransition,omitempty"`
	Status               string `json:"status"`
}

type HostInfo struct {
	ID       string `json:"id"`
	Accounts int    `json:"accounts"`
}

type SourceInfo struct {
	ID           string `json:"id"`
	Account      string `json:"account"`
	Root         string `json:"root"`
	CustomFolder bool   `json:"customFolder,omitempty"`
	Clones       int    `json:"clones"`
}

type CloneInfo struct {
	ID             string      `json:"id"`
	Source         string      `json:"source"`
	Account        string      `json:"account"`
	Root           string      `json:"root"`
	CredentialType string      `json:"credentialType,omitempty"`
	Flags          CloneFlags  `json:"flags"`
	Status         CloneStatus `json:"status"`
}

type CloneFlags struct {
	FetchAllRemotes  bool `json:"fetchAllRemotes,omitempty"`
	Container        bool `json:"container,omitempty"`
	HasWorkspace     bool `json:"hasWorkspace,omitempty"`
	CustomFolder     bool `json:"customFolder,omitempty"`
	AbsoluteFolder   bool `json:"absoluteFolder,omitempty"`
	IdentityOverride bool `json:"identityOverride,omitempty"`
}

// CloneStatus is the last status the window showed; State is "unknown"
// before the first status pass.
type CloneStatus struct {
	State        string `json:"state"`
	Ahead        int    `json:"ahead,omitempty"`
	Behind       int    `json:"behind,omitempty"`
	Modified     int    `json:"modified,omitempty"`
	Untracked    int    `json:"untracked,omitempty"`
	Conflicts    int    `json:"conflicts,omitempty"`
	UpstreamGone bool   `json:"upstreamGone,omitempty"`
}

type RootInfo struct {
	ID      string `json:"id"`
	Default bool   `json:"default"`
	Sources int    `json:"sources"`
	Clones  int    `json:"clones"`
}

type MirrorInfo struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Repos  int    `json:"repos"`
	Push   int    `json:"push"`
	Pull   int    `json:"pull"`
	Errors int    `json:"errors"`
}

// GlobalInfo keeps the values of the global settings that are choices, and
// only the presence or count of those that hold paths, URLs, hostnames,
// names or commands. An unexpected choice reads "other".
type GlobalInfo struct {
	Language             string           `json:"language,omitempty"`
	Theme                string           `json:"theme"`
	PeriodicSync         string           `json:"periodicSync,omitempty"`
	ShowPullPlan         *bool            `json:"showPullPlan,omitempty"`
	NestedScanDepth      int              `json:"nestedScanDepth"`
	PRBadgesEnabled      bool             `json:"prBadgesEnabled"`
	PRIncludeDrafts      bool             `json:"prIncludeDrafts"`
	CheckGlobalGitignore bool             `json:"checkGlobalGitignore"`
	SessionView          string           `json:"sessionView"`
	RemoteTint           string           `json:"remoteTint,omitempty"`
	Local                *SessionPrefInfo `json:"local,omitempty"`
	CredentialSSH        bool             `json:"credentialSsh"`
	SSHFolderSet         bool             `json:"sshFolderSet,omitempty"`
	CredentialGCM        bool             `json:"credentialGcm"`
	GCMHelperSet         bool             `json:"gcmHelperSet,omitempty"`
	GCMCredentialStore   string           `json:"gcmCredentialStore,omitempty"`
	CredentialToken      bool             `json:"credentialToken"`
	WindowSaved          bool             `json:"windowSaved"`
	Counts               GlobalCounts     `json:"counts"`
	Remotes              []RemoteInfo     `json:"remotes"`
}

type SessionPrefInfo struct {
	PeriodicSync     string `json:"periodicSync,omitempty"`
	ShowPullPlan     string `json:"showPullPlan,omitempty"`
	MaxFetchAge      string `json:"maxFetchAge,omitempty"`
	IdleSweep        string `json:"idleSweep,omitempty"`
	SidebarCollapsed *bool  `json:"sidebarCollapsed,omitempty"`
}

type GlobalCounts struct {
	Roots              int `json:"roots"`
	IgnoredClones      int `json:"ignoredClones"`
	Collapsed          int `json:"collapsed"`
	Editors            int `json:"editors"`
	AIHarnesses        int `json:"aiHarnesses"`
	AIHarnessesMissing int `json:"aiHarnessesMissing"`
	TerminalApps       int `json:"terminalApps"`
	Shells             int `json:"shells"`
	TerminalProfiles   int `json:"terminalProfiles"`
	LegacyTerminals    int `json:"legacyTerminals"`
}

// RemoteInfo is a remote host of this computer: what its server last
// reported and its own session choices. Its alias, folder and editor stay
// out.
type RemoteInfo struct {
	ID            string           `json:"id"`
	ServerOS      string           `json:"serverOs,omitempty"`
	ServerArch    string           `json:"serverArch,omitempty"`
	ServerVersion string           `json:"serverVersion,omitempty"`
	Prefs         *SessionPrefInfo `json:"prefs,omitempty"`
}

// CloneState is the live status of one clone. Path joins operations to the
// clone's placeholder and never leaves the process.
type CloneState struct {
	Source, Repo, Path                            string
	State                                         string
	Ahead, Behind, Modified, Untracked, Conflicts int
	UpstreamGone                                  bool
}

var (
	providers       = []string{"github", "gitlab", "gitea", "forgejo", "bitbucket"}
	credentialTypes = []string{"gcm", "ssh", "token"}
	sshKeyTypes     = []string{"ed25519", "rsa", "ecdsa"}
	gcmProviders    = []string{"github", "gitlab", "bitbucket", "generic", "azure-repos"}
	gcmStores       = []string{"keychain", "wincredman", "dpapi", "secretservice", "gpg", "cache", "plaintext", "none"}
	accountStatuses = []string{"unknown", "checking", "ok", "warning", "offline", "error", "none"}
	cloneStates     = []string{"clean", "dirty", "behind", "ahead", "diverged", "conflict", "not cloned",
		"no upstream", "error", "upstream gone", "root offline", "unknown"}
	pullPlans    = []string{"on", "off", "auto"}
	serverOSes   = []string{"linux", "darwin", "windows", "freebsd", "openbsd", "netbsd"}
	serverArches = []string{"amd64", "arm64", "386", "arm"}
	serverVerRE  = regexp.MustCompile(`^v?[0-9]{1,6}(?:\.[0-9]{1,6}){2}(?:-[0-9a-z.-]{1,40})?$`)
)

// choice returns v when it is one of the known values, "" when it is
// empty and "other" otherwise.
func choice(v string, known []string) string {
	switch {
	case v == "":
		return ""
	case slices.Contains(known, v):
		return v
	default:
		return "other"
	}
}

func ordinal(prefix string, n int) string { return fmt.Sprintf("%s-%d", prefix, n) }

// hostOf is the server an account URL names, used only to group accounts
// under one host placeholder.
func hostOf(raw string) string {
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Hostname() != "" {
		return strings.ToLower(u.Hostname())
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

// project builds the anonymised structure of state's configuration, and the
// placeholder of each clone by the digest of its path.
func project(state State) (Structure, map[string]string) {
	s := Structure{
		Accounts: []AccountInfo{}, Hosts: []HostInfo{}, Sources: []SourceInfo{}, Clones: []CloneInfo{},
		Roots: []RootInfo{}, Mirrors: []MirrorInfo{}, Global: GlobalInfo{Theme: "system", Remotes: []RemoteInfo{}},
	}
	byPath := map[string]string{}
	cfg := state.Config
	if cfg == nil {
		return s, byPath
	}

	// Roots in display order; the first is the default.
	for i := range cfg.Global.Roots {
		s.Roots = append(s.Roots, RootInfo{ID: ordinal("root", i+1), Default: i == 0})
	}
	rootOf := func(path string) string {
		if path == "" {
			if len(s.Roots) == 0 {
				return ""
			}
			return s.Roots[0].ID
		}
		for i, root := range cfg.Global.Roots {
			if config.SameRoot(config.ExpandTilde(root), config.ExpandTilde(path)) {
				return s.Roots[i].ID
			}
		}
		return "unlisted"
	}
	countRoot := func(id string, sources, clones int) {
		for i := range s.Roots {
			if s.Roots[i].ID == id {
				s.Roots[i].Sources += sources
				s.Roots[i].Clones += clones
			}
		}
	}

	// Accounts by key order, and the servers they sign in to.
	keys := make([]string, 0, len(cfg.Accounts))
	for key := range cfg.Accounts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	accountIDs := map[string]string{}
	hostIDs := map[string]int{}
	for i, key := range keys {
		acct := cfg.Accounts[key]
		id := ordinal("account", i+1)
		accountIDs[key] = id
		server := hostOf(acct.URL)
		h, ok := hostIDs[server]
		if !ok {
			s.Hosts = append(s.Hosts, HostInfo{ID: ordinal("host", len(s.Hosts)+1)})
			h = len(s.Hosts) - 1
			hostIDs[server] = h
		}
		s.Hosts[h].Accounts++
		info := AccountInfo{
			ID:                   id,
			Provider:             choice(acct.Provider, providers),
			Host:                 s.Hosts[h].ID,
			CredentialType:       choice(acct.DefaultCredentialType, credentialTypes),
			FetchConcurrency:     max(0, acct.FetchConcurrency),
			HasIdentity:          acct.Name != "" && acct.Email != "",
			CredentialTransition: acct.CredentialTransition != nil,
			Status:               "unknown",
		}
		if info.Provider == "" {
			info.Provider = "other"
		}
		if acct.SSH != nil {
			info.SSHKeyType = choice(acct.SSH.KeyType, sshKeyTypes)
		}
		if acct.GCM != nil {
			info.GCMProvider = choice(acct.GCM.Provider, gcmProviders)
			info.GCMUseHTTPPath = acct.GCM.UseHTTPPath
		}
		if status := choice(state.Credentials[key], accountStatuses); status != "" {
			info.Status = status
		}
		s.Accounts = append(s.Accounts, info)
	}

	// The live status of each clone, by source and repo key.
	type ref struct{ source, repo string }
	live := make(map[ref]CloneState, len(state.Clones))
	for _, c := range state.Clones {
		live[ref{c.Source, c.Repo}] = c
	}

	// Sources in file order, and their clones in file order.
	for i, sourceKey := range cfg.OrderedSourceKeys() {
		src := cfg.Sources[sourceKey]
		sourceID := ordinal("source", i+1)
		account := accountIDs[src.Account]
		if account == "" {
			account = "unknown"
		}
		root := rootOf(src.Root)
		s.Sources = append(s.Sources, SourceInfo{
			ID: sourceID, Account: account, Root: root, CustomFolder: src.Folder != "", Clones: len(src.Repos),
		})
		countRoot(root, 1, 0)
		for _, repoKey := range src.OrderedRepoKeys() {
			repo := src.Repos[repoKey]
			id := ordinal("repo", len(s.Clones)+1)
			cloneRoot := root
			if repo.Root != "" {
				cloneRoot = rootOf(repo.Root)
			}
			countRoot(cloneRoot, 0, 1)
			info := CloneInfo{
				ID: id, Source: sourceID, Account: account, Root: cloneRoot,
				CredentialType: choice(repo.CredentialType, credentialTypes),
				Flags: CloneFlags{
					FetchAllRemotes:  repo.FetchAllRemotes,
					Container:        repo.Container,
					HasWorkspace:     repo.Workspace != "",
					CustomFolder:     repo.IdFolder != "" || repo.CloneFolder != "",
					AbsoluteFolder:   isAbsoluteFolder(repo.CloneFolder),
					IdentityOverride: repo.Name != "" || repo.Email != "",
				},
				Status: CloneStatus{State: "unknown"},
			}
			if c, ok := live[ref{sourceKey, repoKey}]; ok {
				info.Status = CloneStatus{
					State: choice(c.State, cloneStates), Ahead: max(0, c.Ahead), Behind: max(0, c.Behind),
					Modified: max(0, c.Modified), Untracked: max(0, c.Untracked), Conflicts: max(0, c.Conflicts),
					UpstreamGone: c.UpstreamGone,
				}
				if info.Status.State == "" {
					info.Status.State = "unknown"
				}
				if c.Path != "" {
					byPath[pathDigest(c.Path)] = id
				}
			}
			s.Clones = append(s.Clones, info)
		}
	}

	for i, mirrorKey := range cfg.OrderedMirrorKeys() {
		m := cfg.Mirrors[mirrorKey]
		info := MirrorInfo{ID: ordinal("mirror", i+1), Source: accountIDs[m.AccountSrc], Target: accountIDs[m.AccountDst], Repos: len(m.Repos)}
		if info.Source == "" {
			info.Source = "unknown"
		}
		if info.Target == "" {
			info.Target = "unknown"
		}
		for _, repo := range m.Repos {
			switch repo.Direction {
			case "push":
				info.Push++
			case "pull":
				info.Pull++
			}
			if repo.Error != "" {
				info.Errors++
			}
		}
		s.Mirrors = append(s.Mirrors, info)
	}

	s.Global = projectGlobal(cfg.Global)
	return s, byPath
}

// isAbsoluteFolder reports whether a clone folder replaces the whole path,
// as Repo.CloneFolder documents: absolute, home-relative or parent-relative.
func isAbsoluteFolder(folder string) bool {
	return strings.HasPrefix(folder, "/") || strings.HasPrefix(folder, "~") || strings.HasPrefix(folder, "..") ||
		strings.HasPrefix(folder, `\\`) || (len(folder) > 1 && folder[1] == ':')
}

func projectGlobal(g config.GlobalConfig) GlobalInfo {
	info := GlobalInfo{
		Language:             choice(g.Language, []string{"en", "es"}),
		Theme:                "system",
		PeriodicSync:         choice(g.PeriodicSync, config.PeriodicSyncChoices),
		NestedScanDepth:      g.NestedScanDepthOrDefault(),
		PRBadgesEnabled:      g.PRBadgesOn(),
		PRIncludeDrafts:      g.PRDraftsIncluded(),
		CheckGlobalGitignore: g.ShouldCheckGlobalGitignore(),
		SessionView:          config.SessionViewTabs,
		RemoteTint:           choice(g.RemoteTint, config.RemoteTintPresets),
		Local:                sessionPrefs(g.Local),
		CredentialSSH:        g.CredentialSSH != nil,
		CredentialGCM:        g.CredentialGCM != nil,
		CredentialToken:      g.CredentialToken != nil,
		WindowSaved:          g.Window != nil,
		Remotes:              []RemoteInfo{},
		Counts: GlobalCounts{
			Roots: len(g.Roots), IgnoredClones: len(g.IgnoredClones), Editors: len(g.Editors),
			AIHarnesses: len(g.AIHarnesses), TerminalApps: len(g.TerminalApps), Shells: len(g.Shells),
			TerminalProfiles: len(g.TerminalProfiles), LegacyTerminals: len(g.Terminals),
		},
	}
	if g.Theme == "light" || g.Theme == "dark" {
		info.Theme = g.Theme
	}
	if g.ShowPullPlan != nil {
		v := *g.ShowPullPlan
		info.ShowPullPlan = &v
	}
	if v := choice(g.SessionView, []string{config.SessionViewTabs, config.SessionViewPill}); v != "" {
		info.SessionView = v
	}
	if g.CredentialSSH != nil {
		info.SSHFolderSet = g.CredentialSSH.SSHFolder != ""
	}
	if g.CredentialGCM != nil {
		info.GCMHelperSet = g.CredentialGCM.Helper != ""
		info.GCMCredentialStore = choice(g.CredentialGCM.CredentialStore, gcmStores)
	}
	if g.Collapsed != nil {
		info.Counts.Collapsed = len(g.Collapsed.Sources) + len(g.Collapsed.Repos)
	}
	for _, h := range g.AIHarnesses {
		if h.Missing {
			info.Counts.AIHarnessesMissing++
		}
	}
	for i, r := range g.Remotes {
		remote := RemoteInfo{
			ID:         ordinal("remote", i+1),
			ServerOS:   choice(r.ServerOS, serverOSes),
			ServerArch: choice(r.ServerArch, serverArches),
			Prefs: sessionPrefs(&config.SessionPrefs{
				PeriodicSync: r.PeriodicSync, ShowPullPlan: r.ShowPullPlan, SidebarCollapsed: r.SidebarCollapsed,
				MaxFetchAge: r.MaxFetchAge, IdleSweep: r.IdleSweep,
			}),
		}
		if r.ServerVersion != "" {
			remote.ServerVersion = "other"
			if serverVerRE.MatchString(r.ServerVersion) {
				remote.ServerVersion = r.ServerVersion
			}
		}
		info.Remotes = append(info.Remotes, remote)
	}
	return info
}

func sessionPrefs(p *config.SessionPrefs) *SessionPrefInfo {
	if p == nil {
		return nil
	}
	info := &SessionPrefInfo{
		PeriodicSync: choice(p.PeriodicSync, config.PeriodicSyncChoices),
		ShowPullPlan: choice(p.ShowPullPlan, pullPlans),
		MaxFetchAge:  choice(p.MaxFetchAge, config.MaxFetchAgeChoices),
		IdleSweep:    choice(p.IdleSweep, config.IdleSweepChoices),
	}
	if p.SidebarCollapsed != nil {
		v := *p.SidebarCollapsed
		info.SidebarCollapsed = &v
	}
	if *info == (SessionPrefInfo{}) {
		return nil
	}
	return info
}
