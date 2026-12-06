package harness

import (
	"os"
	"path"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// desktopCategory marks the rows of the catalog's desktop table (#611). The
// command-line parser never accepts this category, so a desktop row is
// never a terminal harness, and RemoteCommand never accepts one.
const desktopCategory = "Agentic Desktop"

// Launch modes of a desktop app on one OS, from the catalog's "Launch mode"
// column: LaunchFolder opens the app on a folder through its folder link,
// LaunchOpen only opens the app or brings it forward, LaunchNone means the
// vendor does not ship the app for that OS.
const (
	LaunchFolder = "folder"
	LaunchOpen   = "open"
	LaunchNone   = "none"
)

// Operating systems named in the "Launch mode" column, as runtime.GOOS
// spells them.
const (
	osWindows = "windows"
	osDarwin  = "darwin"
	osLinux   = "linux"
)

// DesktopApp is one row of the catalog's desktop table: an AI desktop app
// gitbox detects next to the command-line harnesses. Every field comes from
// the catalog, so a new row adds a detectable app with no Go change.
type DesktopApp struct {
	Name     string // display name, markdown bold stripped
	Category string // always desktopCategory
	// WindowsFamily and WindowsAppID come from the AUMID in the Windows
	// column ("<package family>!<app id>"); empty when the app has no
	// Windows package.
	WindowsFamily string
	WindowsAppID  string
	// MacBundleID is the bundle identifier and MacBundle the bundle folder
	// name ("ChatGPT.app") the macOS column lists.
	MacBundleID string
	MacBundle   string
	// LinuxDesktopID is the .desktop file name the Linux column lists.
	LinuxDesktopID string
	// FolderURL is the folder link with one {folder} placeholder for the
	// URL-encoded absolute folder; empty when the app takes no folder.
	FolderURL string
	// Launch maps an OS ("windows", "darwin", "linux") to its launch mode.
	// An OS the row does not name has no mode.
	Launch map[string]string
}

// AUMID returns the Windows application user model ID of the app, or ""
// when it has no Windows package.
func (a DesktopApp) AUMID() string {
	if a.WindowsFamily == "" {
		return ""
	}
	return a.WindowsFamily + "!" + a.WindowsAppID
}

var (
	// aumidRE is "<package name>_<publisher id>!<app id>". Package names
	// hold letters, digits, dots and hyphens; the publisher id is 13
	// lower-case base32 characters.
	aumidRE       = regexp.MustCompile(`^([A-Za-z0-9.-]+_[a-z0-9]{13})!([A-Za-z][A-Za-z0-9.]*)$`)
	bundleIDRE    = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	bundleRE      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]*\.app$`)
	desktopIDRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.desktop$`)
	folderURLRE   = regexp.MustCompile(`^[a-z][a-z0-9+.-]*://[^\s{}]*\{folder\}[^\s{}]*$`)
	launchTokenRE = regexp.MustCompile(`^(windows|macos|linux)=(folder|open|none)$`)
)

// launchOS maps the catalog's OS names to runtime.GOOS values.
var launchOS = map[string]string{"windows": osWindows, "macos": osDarwin, "linux": osLinux}

// KnownDesktopApps parses the embedded catalog and returns its desktop
// rows in table order.
func KnownDesktopApps() []DesktopApp {
	return parseDesktopApps(directoryMarkdown)
}

// DesktopAppByName returns the catalog desktop app with the given name.
func DesktopAppByName(name string) (DesktopApp, bool) {
	for _, app := range KnownDesktopApps() {
		if app.Name == name {
			return app, true
		}
	}
	return DesktopApp{}, false
}

// parseDesktopApps is the testable core of KnownDesktopApps. Columns:
// name, company, category, Windows AUMID, macOS bundle id and bundle,
// Linux .desktop id, folder link, launch mode, URL. A cell token that does
// not have the expected shape is dropped, never guessed at; a row left
// with no detection key on any OS is skipped.
func parseDesktopApps(md string) []DesktopApp {
	var apps []DesktopApp
	for line := range strings.SplitSeq(md, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") || isAlignmentRow(line) {
			continue
		}
		cells := splitRow(line)
		if len(cells) < 8 || cleanPlainCell(cells[2]) != desktopCategory {
			continue
		}
		app := DesktopApp{Name: cleanName(cells[0]), Category: desktopCategory, Launch: map[string]string{}}
		if app.Name == "" {
			continue
		}
		if toks := backtickTokens(cells[3]); len(toks) == 1 {
			if m := aumidRE.FindStringSubmatch(toks[0]); m != nil {
				app.WindowsFamily, app.WindowsAppID = m[1], m[2]
			}
		}
		for _, tok := range backtickTokens(cells[4]) {
			switch {
			case bundleRE.MatchString(tok):
				app.MacBundle = tok
			case bundleIDRE.MatchString(tok):
				app.MacBundleID = tok
			}
		}
		if toks := backtickTokens(cells[5]); len(toks) == 1 && desktopIDRE.MatchString(toks[0]) {
			app.LinuxDesktopID = toks[0]
		}
		if toks := backtickTokens(cells[6]); len(toks) == 1 && folderURLRE.MatchString(toks[0]) &&
			strings.Count(toks[0], "{folder}") == 1 {
			app.FolderURL = toks[0]
		}
		for _, tok := range backtickTokens(cells[7]) {
			if m := launchTokenRE.FindStringSubmatch(tok); m != nil {
				app.Launch[launchOS[m[1]]] = m[2]
			}
		}
		if app.WindowsFamily == "" && app.MacBundle == "" && app.LinuxDesktopID == "" {
			continue
		}
		apps = append(apps, app)
	}
	return apps
}

// DesktopProbe reports where a desktop app is installed on this computer:
// its Windows package family name, macOS bundle path or Linux .desktop
// file, or "" when it is not installed. A probe only reads the filesystem
// and the registry; it never starts a process or touches the network, so
// the background sync may call it from any goroutine.
type DesktopProbe func(DesktopApp) string

// desktopEnv is what a probe reads from the host. Tests fill it with fakes
// so every OS branch runs on every host.
type desktopEnv struct {
	home     string
	getenv   func(string) string
	exists   func(string) bool // a regular file or folder is there
	packages func() []string   // Windows: registered package full names
}

// NewDesktopProbe returns the probe of this computer for one sync pass.
// The Windows package list is read once per probe, on first use.
func NewDesktopProbe() DesktopProbe {
	home, _ := os.UserHomeDir()
	return newDesktopProbeFor(runtime.GOOS, desktopEnv{
		home:     home,
		getenv:   os.Getenv,
		exists:   func(p string) bool { _, err := os.Stat(p); return err == nil },
		packages: windowsPackages,
	})
}

// newDesktopProbeFor builds the probe of one OS from env.
func newDesktopProbeFor(goos string, env desktopEnv) DesktopProbe {
	switch goos {
	case osWindows:
		packages := sync.OnceValue(env.packages)
		return func(app DesktopApp) string { return probeWindows(app, packages()) }
	case osDarwin:
		return func(app DesktopApp) string { return probeDarwin(app, env.home, env.exists) }
	case osLinux:
		return func(app DesktopApp) string { return probeLinux(app, env.home, env.getenv, env.exists) }
	}
	return func(DesktopApp) string { return "" }
}

// probeWindows finds the app's package among the package full names
// registered for this user ("<name>_<version>_<arch>_<resource>_<publisher
// id>") and returns its family name ("<name>_<publisher id>"). Package
// names compare case-insensitively, as Windows does.
func probeWindows(app DesktopApp, packages []string) string {
	if app.WindowsFamily == "" {
		return ""
	}
	i := strings.LastIndexByte(app.WindowsFamily, '_')
	name, publisher := app.WindowsFamily[:i], app.WindowsFamily[i+1:]
	for _, full := range packages {
		parts := strings.Split(full, "_")
		if len(parts) == 5 && strings.EqualFold(parts[0], name) && strings.EqualFold(parts[4], publisher) {
			return app.WindowsFamily
		}
	}
	return ""
}

// probeDarwin looks for the app's bundle in /Applications, then in
// ~/Applications. The bundle id is not read back from Info.plist, which may
// be a binary plist: the bundle path is the signal.
func probeDarwin(app DesktopApp, home string, exists func(string) bool) string {
	if app.MacBundle == "" {
		return ""
	}
	dirs := []string{"/Applications"}
	if home != "" {
		dirs = append(dirs, path.Join(home, "Applications"))
	}
	for _, dir := range dirs {
		if p := path.Join(dir, app.MacBundle); exists(p) {
			return p
		}
	}
	return ""
}

// probeLinux looks for the app's .desktop file where desktop environments
// look for one: $XDG_DATA_HOME, every $XDG_DATA_DIRS entry, and the Flatpak
// and Snap export folders.
func probeLinux(app DesktopApp, home string, getenv func(string) string, exists func(string) bool) string {
	if app.LinuxDesktopID == "" {
		return ""
	}
	for _, dir := range linuxApplicationDirs(home, getenv) {
		if p := path.Join(dir, app.LinuxDesktopID); exists(p) {
			return p
		}
	}
	return ""
}

// linuxApplicationDirs lists the applications folders in lookup order,
// with the XDG Base Directory defaults when the variables are unset.
func linuxApplicationDirs(home string, getenv func(string) string) []string {
	var dataDirs []string
	if d := getenv("XDG_DATA_HOME"); strings.HasPrefix(d, "/") {
		dataDirs = append(dataDirs, d)
	} else if home != "" {
		dataDirs = append(dataDirs, path.Join(home, ".local/share"))
	}
	system := getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}
	for d := range strings.SplitSeq(system, ":") {
		if strings.HasPrefix(d, "/") {
			dataDirs = append(dataDirs, d)
		}
	}
	if home != "" {
		dataDirs = append(dataDirs, path.Join(home, ".local/share/flatpak/exports/share"))
	}
	dataDirs = append(dataDirs, "/var/lib/flatpak/exports/share")
	var out []string
	for _, d := range dataDirs {
		out = append(out, path.Join(d, "applications"))
	}
	return append(out, "/var/lib/snapd/desktop/applications")
}
