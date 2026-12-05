package config

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// RemoteEntry is one remote-mode destination (#233). Alias is an ssh_config
// Host alias or a host name that only the system ssh resolves, optionally
// with the user before an '@' (#485): gitbox stores no other hostname, user
// or key.
type RemoteEntry struct {
	Alias string `json:"alias"`
	// ServerDir overrides where gitbox-server is installed on the remote,
	// for homes mounted noexec. Empty means the default under the home.
	ServerDir string `json:"server_dir,omitempty"`
	// Editor is the remote-capable editor command. Empty means auto.
	Editor string `json:"editor,omitempty"`
	// ServerOS, ServerArch and ServerVersion are what the host's server
	// reported the last time this remote's window connected, and
	// LastConnected when (RFC 3339). The Remote hosts window shows them
	// (#330); nothing else depends on them.
	ServerOS      string `json:"server_os,omitempty"`
	ServerArch    string `json:"server_arch,omitempty"`
	ServerVersion string `json:"server_version,omitempty"`
	LastConnected string `json:"last_connected,omitempty"`
	// Window holds the geometry of this remote's own window, so it never
	// fights the local window over global.window.
	Window *WindowState `json:"window,omitempty"`
	// PeriodicSync, ShowPullPlan and SidebarCollapsed are this remote
	// session's own preferences (#385), as in SessionPrefs; unset falls
	// back to the general value. Builds from before #385 drop them on save,
	// and builds from before #436 drop MaxFetchAge and IdleSweep.
	PeriodicSync     string `json:"periodic_sync,omitempty"`
	ShowPullPlan     string `json:"show_pull_plan,omitempty"`
	SidebarCollapsed *bool  `json:"sidebar_collapsed,omitempty"`
	MaxFetchAge      string `json:"max_fetch_age,omitempty"`
	IdleSweep        string `json:"idle_sweep,omitempty"`
}

// SessionPrefs are the preferences one session keeps for itself (#385):
// global.local for this machine's session, the same keys on a RemoteEntry
// for a remote one. An unset value falls back to the general key of
// ClientPrefs. The values are the Settings choices, so "off" and "auto"
// are stored as such and only the empty value means unset.
type SessionPrefs struct {
	// PeriodicSync is the quick check interval, one of
	// PeriodicSyncChoices.
	PeriodicSync string `json:"periodic_sync,omitempty"`
	// ShowPullPlan is "on", "off" or "auto", which reads as off (#473).
	ShowPullPlan     string `json:"show_pull_plan,omitempty"`
	SidebarCollapsed *bool  `json:"sidebar_collapsed,omitempty"`
	// MaxFetchAge is the maximum full-fetch age, one of
	// MaxFetchAgeChoices, and IdleSweep "on" or "off" (#436). They have no
	// general key: unset means the default (FreshnessChoicesFor).
	MaxFetchAge string `json:"max_fetch_age,omitempty"`
	IdleSweep   string `json:"idle_sweep,omitempty"`
	// Window is the geometry of the window whose default session this is:
	// the main window, in every view of its sessions, for the local
	// session; a remote window for its remote (see WindowFor).
	Window *WindowState `json:"window,omitempty"`
}

func (s SessionPrefs) clone() SessionPrefs {
	if s.SidebarCollapsed != nil {
		v := *s.SidebarCollapsed
		s.SidebarCollapsed = &v
	}
	s.Window = cloneWindow(s.Window)
	return s
}

func (s SessionPrefs) empty() bool {
	return s.PeriodicSync == "" && s.ShowPullPlan == "" && s.SidebarCollapsed == nil && s.Window == nil &&
		s.MaxFetchAge == "" && s.IdleSweep == ""
}

func (r *RemoteEntry) sessionPrefs() SessionPrefs {
	return SessionPrefs{PeriodicSync: r.PeriodicSync, ShowPullPlan: r.ShowPullPlan, SidebarCollapsed: r.SidebarCollapsed, Window: r.Window,
		MaxFetchAge: r.MaxFetchAge, IdleSweep: r.IdleSweep}
}

func (r *RemoteEntry) setSessionPrefs(s SessionPrefs) {
	r.PeriodicSync, r.ShowPullPlan, r.SidebarCollapsed, r.Window = s.PeriodicSync, s.ShowPullPlan, s.SidebarCollapsed, s.Window
	r.MaxFetchAge, r.IdleSweep = s.MaxFetchAge, s.IdleSweep
}

// ClientPrefs are the global keys that belong to the machine showing the
// window, not to the host that has the data. In remote mode the client reads
// and writes them in its own gitbox.json and lays them over the config that
// comes from the server. Every other global key is domain data.
//
// SidebarCollapsed is collapsed.sidebar: the rest of collapsed names
// accounts, sources and repos, so it stays with the domain.
type ClientPrefs struct {
	Theme            string
	Language         string
	ShowPullPlan     *bool
	Window           *WindowState
	SidebarCollapsed bool
	Editors          []EditorEntry
	Terminals        []TerminalEntry
	TerminalApps     []TerminalApp
	Shells           []ShellEntry
	TerminalProfiles []TerminalProfile
	PeriodicSync     string

	Remotes    []RemoteEntry
	RemoteTint string
	// Local is global.local, the local session's own preferences (#385).
	Local *SessionPrefs
	// SessionView is global.session_view, the view of the main window's
	// sessions (#391); empty means tabs.
	SessionView string
	// CloneLayout is global.clone_layout, where an opened clone shows
	// (#547); empty means split.
	CloneLayout string
	// CloneSplit is global.clone_split, the list's share of the width in
	// the split layout (#570); 0 means the default.
	CloneSplit float64
	// HistoryDetail is global.history_detail, the place and size of the
	// History's version detail (#574); nil means the defaults.
	HistoryDetail *HistoryDetail
	// OpenSessions is global.open_sessions, the host sessions the main
	// window had open when it last quit (#523); nil when it had none.
	OpenSessions *OpenSessions
}

// OpenSessions are the host sessions open in the main window at its last
// quit (#523): their aliases in the order the window showed them, and the
// alias of the one it showed, empty when it showed this computer.
type OpenSessions struct {
	Hosts  []string `json:"hosts"`
	Active string   `json:"active,omitempty"`
}

// ExtractPrefs returns a detached copy of the client keys of c.
func ExtractPrefs(c *Config) ClientPrefs {
	g := &c.Global
	p := ClientPrefs{
		Theme:            g.Theme,
		Language:         g.Language,
		ShowPullPlan:     g.ShowPullPlan,
		Window:           g.Window,
		SidebarCollapsed: g.Collapsed != nil && g.Collapsed.Sidebar,
		Editors:          g.Editors,
		Terminals:        g.Terminals,
		TerminalApps:     g.TerminalApps,
		Shells:           g.Shells,
		TerminalProfiles: g.TerminalProfiles,
		PeriodicSync:     g.PeriodicSync,
		Remotes:          g.Remotes,
		RemoteTint:       g.RemoteTint,
		Local:            g.Local,
		SessionView:      g.SessionView,
		CloneLayout:      g.CloneLayout,
		CloneSplit:       g.CloneSplit,
		HistoryDetail:    g.HistoryDetail,
		OpenSessions:     g.OpenSessions,
	}
	return p.clone()
}

// ApplyPrefs overwrites the client keys of c with a detached copy of p. It
// leaves every domain key alone, including the rest of collapsed.
func ApplyPrefs(c *Config, p ClientPrefs) {
	p = p.clone()
	g := &c.Global
	g.Theme = p.Theme
	g.Language = p.Language
	g.ShowPullPlan = p.ShowPullPlan
	g.Window = p.Window
	g.Editors = p.Editors
	g.Terminals = p.Terminals
	g.TerminalApps = p.TerminalApps
	g.Shells = p.Shells
	g.TerminalProfiles = p.TerminalProfiles
	g.PeriodicSync = p.PeriodicSync
	g.Remotes = p.Remotes
	g.RemoteTint = p.RemoteTint
	g.Local = p.Local
	g.SessionView = p.SessionView
	g.CloneLayout = p.CloneLayout
	g.CloneSplit = p.CloneSplit
	g.HistoryDetail = p.HistoryDetail
	g.OpenSessions = p.OpenSessions

	switch {
	case p.SidebarCollapsed && g.Collapsed == nil:
		g.Collapsed = &CollapsedState{Sidebar: true}
	case g.Collapsed != nil:
		// Copy before writing: the state may be shared with another Config.
		cs := *g.Collapsed
		cs.Sidebar = p.SidebarCollapsed
		g.Collapsed = &cs
	}
}

// StripClientPrefs zeroes the client keys of c. The server uses it on every
// config it sends: the client supplies its own.
func StripClientPrefs(c *Config) {
	ApplyPrefs(c, ClientPrefs{})
	if cs := c.Global.Collapsed; cs != nil && len(cs.Sources) == 0 && len(cs.Repos) == 0 && cs.View == "" {
		c.Global.Collapsed = nil
	}
}

// PreserveClientPrefs copies the client keys of onDisk into dst. The server
// calls it before every save, so a host that also runs GitboxApp locally
// keeps its own theme, editors, window geometry and remotes.
func PreserveClientPrefs(dst, onDisk *Config) {
	ApplyPrefs(dst, ExtractPrefs(onDisk))
}

// Session returns the own preferences of a session: the local session's
// when alias is empty, otherwise that remote's. It reports false when alias
// names no remote.
func (p *ClientPrefs) Session(alias string) (SessionPrefs, bool) {
	if alias == "" {
		if p.Local == nil {
			return SessionPrefs{}, true
		}
		return p.Local.clone(), true
	}
	if r := p.remote(alias); r != nil {
		return r.sessionPrefs().clone(), true
	}
	return SessionPrefs{}, false
}

// UpdateSession changes the own preferences of a session and leaves every
// other session and the general values alone. A local session left with no
// value of its own drops global.local. It reports false when alias names no
// remote.
func (p *ClientPrefs) UpdateSession(alias string, change func(*SessionPrefs)) bool {
	s, ok := p.Session(alias)
	if !ok {
		return false
	}
	change(&s)
	if alias != "" {
		p.remote(alias).setSessionPrefs(s)
		return true
	}
	p.Local = nil
	if !s.empty() {
		p.Local = &s
	}
	return true
}

// PeriodicSyncFor is the quick check interval of a session: its own when
// set to a valid choice, otherwise the general one, otherwise
// DefaultPeriodicSync.
func (p *ClientPrefs) PeriodicSyncFor(alias string) string {
	s, _ := p.Session(alias)
	if ValidPeriodicSync(s.PeriodicSync) {
		return s.PeriodicSync
	}
	if ValidPeriodicSync(p.PeriodicSync) {
		return p.PeriodicSync
	}
	return DefaultPeriodicSync
}

// ShowPullPlanFor is whether a session shows the plan before Pull all: its
// own choice when set, otherwise the general one. nil, and "auto", mean off.
func (p *ClientPrefs) ShowPullPlanFor(alias string) *bool {
	s, _ := p.Session(alias)
	switch s.ShowPullPlan {
	case "auto":
		return nil
	case "on", "off":
		show := s.ShowPullPlan == "on"
		return &show
	}
	if p.ShowPullPlan == nil {
		return nil
	}
	show := *p.ShowPullPlan
	return &show
}

// SidebarCollapsedFor is whether a session folds its sidebar to the rail:
// its own value when set, otherwise the general one.
func (p *ClientPrefs) SidebarCollapsedFor(alias string) bool {
	if s, _ := p.Session(alias); s.SidebarCollapsed != nil {
		return *s.SidebarCollapsed
	}
	return p.SidebarCollapsed
}

// ForSession returns a detached copy of p with the general periodic sync,
// pull plan and sidebar values replaced by what the session resolves to,
// for showing that session. Never save the result: it would turn session
// values into general ones.
func (p *ClientPrefs) ForSession(alias string) ClientPrefs {
	out := p.clone()
	out.PeriodicSync = p.PeriodicSyncFor(alias)
	if out.PeriodicSync == "off" {
		out.PeriodicSync = "" // the general key stores off as empty
	}
	out.ShowPullPlan = p.ShowPullPlanFor(alias)
	out.SidebarCollapsed = p.SidebarCollapsedFor(alias)
	return out
}

// ValidPeriodicSync reports whether v is a quick check interval choice.
func ValidPeriodicSync(v string) bool { return slices.Contains(PeriodicSyncChoices, v) }

// WindowFor returns the saved geometry of the window for a destination.
// With a window per session (perSession), that is the session's own: the
// local session's global.local.window, falling back to global.window, or
// that remote's window. Otherwise every session shares the one window of
// global.window.
func (p *ClientPrefs) WindowFor(alias string, perSession bool) *WindowState {
	if !perSession {
		return p.Window
	}
	s, _ := p.Session(alias)
	if alias == "" && s.Window == nil {
		return cloneWindow(p.Window)
	}
	return s.Window
}

// SetWindow stores the geometry of the window for a destination, where
// WindowFor reads it. It reports false when alias names no remote.
func (p *ClientPrefs) SetWindow(alias string, perSession bool, ws *WindowState) bool {
	if !perSession {
		p.Window = ws
		return true
	}
	return p.UpdateSession(alias, func(s *SessionPrefs) { s.Window = ws })
}

// RemoteFacts are the last-known facts of a remote (#330).
type RemoteFacts struct {
	ServerOS, ServerArch, ServerVersion string
	LastConnected                       time.Time
}

// SetRemoteFacts records what a remote's server reported on connecting. It
// reports false when alias names no remote.
func (p *ClientPrefs) SetRemoteFacts(alias string, f RemoteFacts) bool {
	r := p.remote(alias)
	if r == nil {
		return false
	}
	r.ServerOS, r.ServerArch, r.ServerVersion = f.ServerOS, f.ServerArch, f.ServerVersion
	r.LastConnected = f.LastConnected.UTC().Format(time.RFC3339)
	return true
}

// ForgetRemoteServer clears the server version recorded for a remote after
// its server was uninstalled (#336). The host's system and the last
// connection stay: they still describe the host. It reports false when
// alias names no remote.
func (p *ClientPrefs) ForgetRemoteServer(alias string) bool {
	r := p.remote(alias)
	if r == nil {
		return false
	}
	r.ServerVersion = ""
	return true
}

func (p *ClientPrefs) remote(alias string) *RemoteEntry {
	for i := range p.Remotes {
		if p.Remotes[i].Alias == alias {
			return &p.Remotes[i]
		}
	}
	return nil
}

func (p ClientPrefs) clone() ClientPrefs {
	if p.ShowPullPlan != nil {
		show := *p.ShowPullPlan
		p.ShowPullPlan = &show
	}
	p.Window = cloneWindow(p.Window)
	p.Editors = slices.Clone(p.Editors)
	p.Terminals = slices.Clone(p.Terminals)
	for i := range p.Terminals {
		p.Terminals[i].Args = slices.Clone(p.Terminals[i].Args)
	}
	p.TerminalApps = slices.Clone(p.TerminalApps)
	for i := range p.TerminalApps {
		p.TerminalApps[i].ArgsTemplate = slices.Clone(p.TerminalApps[i].ArgsTemplate)
	}
	p.Shells = slices.Clone(p.Shells)
	for i := range p.Shells {
		p.Shells[i].Args = slices.Clone(p.Shells[i].Args)
	}
	p.TerminalProfiles = slices.Clone(p.TerminalProfiles)
	for i := range p.TerminalProfiles {
		p.TerminalProfiles[i].Args = slices.Clone(p.TerminalProfiles[i].Args)
	}
	p.Remotes = slices.Clone(p.Remotes)
	for i := range p.Remotes {
		p.Remotes[i].setSessionPrefs(p.Remotes[i].sessionPrefs().clone())
	}
	if p.Local != nil {
		local := p.Local.clone()
		p.Local = &local
	}
	if p.HistoryDetail != nil {
		detail := *p.HistoryDetail
		p.HistoryDetail = &detail
	}
	if p.OpenSessions != nil {
		open := OpenSessions{Hosts: slices.Clone(p.OpenSessions.Hosts), Active: p.OpenSessions.Active}
		p.OpenSessions = &open
	}
	return p
}

func cloneWindow(ws *WindowState) *WindowState {
	if ws == nil {
		return nil
	}
	c := *ws
	return &c
}

// remoteAliasRE keeps an alias a single ssh argument that can never be read
// as an option or carry shell syntax: a host of letters, digits, '.', '_'
// and '-', optionally after one user of the same characters and an '@'
// (#485). Neither part starts with '-', so neither reaches a ProxyCommand's
// %r or %h as an option. sshtarget.ts uses the same literal.
var remoteAliasRE = regexp.MustCompile(`^(?:[A-Za-z0-9._][A-Za-z0-9._-]*@)?[A-Za-z0-9._][A-Za-z0-9._-]*$`)

// MaxRemoteAlias is the longest alias, in bytes.
const MaxRemoteAlias = 64

// RemoteTintPresets are the colors a remote window can be tinted with
// (#331). The first one is the default. Only these are accepted: the
// frontend's contrast test covers each of them in both themes.
var RemoteTintPresets = []string{"#3b82f6", "#14b8a6", "#8b5cf6", "#f59e0b", "#f43f5e", "#22c55e"}

// DefaultRemoteTint is the tint of a configuration without the key.
var DefaultRemoteTint = RemoteTintPresets[0]

// RemoteTintOf is the tint a saved value stands for: the value when it is a
// preset, otherwise the default blue.
func RemoteTintOf(saved string) string {
	saved = strings.ToLower(strings.TrimSpace(saved))
	if slices.Contains(RemoteTintPresets, saved) {
		return saved
	}
	return DefaultRemoteTint
}

// The views of the main window's sessions (#356, #391): one tab per
// session, or a pill that switches in place.
const (
	SessionViewTabs = "tabs"
	SessionViewPill = "pill"
)

// SessionViews are the values of global.session_view; the first one is the
// view of a configuration without the key.
var SessionViews = []string{SessionViewTabs, SessionViewPill}

// SessionViewOf is the view a saved global.session_view stands for: the
// value when it is one of SessionViews, otherwise tabs. A hand-edited
// unknown value still loads.
func SessionViewOf(saved string) string {
	saved = strings.ToLower(strings.TrimSpace(saved))
	if slices.Contains(SessionViews, saved) {
		return saved
	}
	return SessionViewTabs
}

// The layouts of an opened clone (#547): beside the list, on its own page
// over the list, or under its row with a control that opens its page.
const (
	CloneLayoutSplit  = "split"
	CloneLayoutPage   = "page"
	CloneLayoutInline = "inline"
)

// CloneLayouts are the values of global.clone_layout; the first one is the
// layout of a configuration without the key.
var CloneLayouts = []string{CloneLayoutSplit, CloneLayoutPage, CloneLayoutInline}

// CloneLayoutOf is the layout a saved global.clone_layout stands for: the
// value when it is one of CloneLayouts, otherwise split. A hand-edited
// unknown value still loads.
func CloneLayoutOf(saved string) string {
	saved = strings.ToLower(strings.TrimSpace(saved))
	if slices.Contains(CloneLayouts, saved) {
		return saved
	}
	return CloneLayoutSplit
}

// The list's share of the width in the split layout (#570): the default,
// and the range a saved global.clone_split may hold.
const (
	DefaultCloneSplit = 0.42
	CloneSplitMin     = 0.15
	CloneSplitMax     = 0.85
)

// CloneSplitOf is the share a saved global.clone_split stands for: the
// value when it lies within CloneSplitMin and CloneSplitMax, otherwise the
// default. An absent, zero or hand-edited value out of range still loads.
func CloneSplitOf(saved float64) float64 {
	if saved >= CloneSplitMin && saved <= CloneSplitMax {
		return saved
	}
	return DefaultCloneSplit
}

// HistoryDetail is global.history_detail (#574): where the History shows a
// version's detail and its size. Each zero value stands for its default, so
// the file only holds what the user moved.
type HistoryDetail struct {
	// Place is "below" for the detail under the graph, "full" for the
	// detail under both the list and the History in the split layout
	// (#580); empty means to the right of the graph.
	Place string `json:"place,omitempty"`
	// Width is the detail's width to the right of the graph, in pixels.
	Width int `json:"width,omitempty"`
	// Height is the graph's height with the detail below it, in pixels.
	Height int `json:"height,omitempty"`
	// Dock is the detail's height under the list and the History, in
	// pixels (#580).
	Dock int `json:"dock,omitempty"`
}

// The places of the History's version detail, the default sizes and the
// range a saved size may hold (#574, #580).
const (
	HistoryDetailRight         = "right"
	HistoryDetailBelow         = "below"
	HistoryDetailFull          = "full"
	DefaultHistoryDetailWidth  = 380
	HistoryDetailWidthMin      = 300
	HistoryDetailWidthMax      = 4000
	DefaultHistoryDetailHeight = 232
	HistoryDetailHeightMin     = 120
	HistoryDetailHeightMax     = 4000
	DefaultHistoryDetailDock   = 320
	HistoryDetailDockMin       = 200
	HistoryDetailDockMax       = 4000
)

// HistoryDetailOf is the detail a saved global.history_detail stands for,
// with every value filled in: an absent, unknown or out-of-range value
// reads as its default, so a hand-edited file still loads.
func HistoryDetailOf(saved *HistoryDetail) HistoryDetail {
	out := HistoryDetail{Place: HistoryDetailRight, Width: DefaultHistoryDetailWidth, Height: DefaultHistoryDetailHeight, Dock: DefaultHistoryDetailDock}
	if saved == nil {
		return out
	}
	switch place := strings.ToLower(strings.TrimSpace(saved.Place)); place {
	case HistoryDetailBelow, HistoryDetailFull:
		out.Place = place
	}
	if saved.Width >= HistoryDetailWidthMin && saved.Width <= HistoryDetailWidthMax {
		out.Width = saved.Width
	}
	if saved.Height >= HistoryDetailHeightMin && saved.Height <= HistoryDetailHeightMax {
		out.Height = saved.Height
	}
	if saved.Dock >= HistoryDetailDockMin && saved.Dock <= HistoryDetailDockMax {
		out.Dock = saved.Dock
	}
	return out
}

// ValidRemoteAlias reports whether alias may name a remote: 1 to 64 bytes of
// letters, digits, '.', '_' or '-', with at most one '@' between a non-empty
// user and host, and neither part starting with '-'.
func ValidRemoteAlias(alias string) bool {
	return len(alias) <= MaxRemoteAlias && remoteAliasRE.MatchString(alias) && !strings.HasPrefix(alias, "-")
}

// remoteDriveRE matches the start of an absolute path on a Windows remote.
var remoteDriveRE = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// ValidateRemotes checks global.remotes: well-formed unique aliases, and a
// server_dir that is absolute or starts with "~/".
func ValidateRemotes(remotes []RemoteEntry) error {
	seen := make(map[string]bool, len(remotes))
	for i, r := range remotes {
		if !ValidRemoteAlias(r.Alias) {
			return fmt.Errorf("global.remotes[%d]: alias %q must be 1 to 64 letters, digits, '.', '_' or '-', optionally with one user@ before the host, and neither part may start with '-'", i, r.Alias)
		}
		if seen[r.Alias] {
			return fmt.Errorf("global.remotes[%d]: duplicate alias %q", i, r.Alias)
		}
		seen[r.Alias] = true
		if d := r.ServerDir; d != "" && !strings.HasPrefix(d, "/") && !strings.HasPrefix(d, "~/") && !remoteDriveRE.MatchString(d) {
			return fmt.Errorf("global.remotes[%d]: server_dir %q must be absolute or start with \"~/\"", i, d)
		}
	}
	return nil
}
