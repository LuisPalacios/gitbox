package harness

import (
	"errors"
	"net/url"
	"strings"
)

// Refusals of DesktopApp.LaunchArgv. Each text is the i18n key the window
// shows, so no folder, link or command line reaches the message.
var (
	// ErrDesktopUnavailable: the row has no launch mode for this OS, or the
	// mode is "none".
	ErrDesktopUnavailable = errors.New("aiTools.desktopUnavailable")
	// ErrDesktopIncomplete: the row lacks the key its launch mode needs on
	// this OS (an AUMID, a bundle id, a desktop id or a folder link).
	ErrDesktopIncomplete = errors.New("aiTools.desktopIncomplete")
)

// DesktopAppByName returns the catalog's desktop row with this name.
func DesktopAppByName(name string) (DesktopApp, bool) {
	for _, app := range KnownDesktopApps() {
		if app.Name == name {
			return app, true
		}
	}
	return DesktopApp{}, false
}

// LaunchArgv builds the command line that starts the app on goos, from the
// catalog row alone: the folder only fills the URL-encoded {folder} slot of
// the folder link. folderPassed reports whether the app got the folder;
// open mode, and folder mode with an empty folder, start the app or bring
// it forward instead.
//
//   - windows: rundll32.exe url.dll,FileProtocolHandler "<folder link>"
//     in folder mode, explorer.exe shell:AppsFolder\<AUMID> in open mode.
//     The URL handler resolves every registered protocol, as pkg/git's
//     browser opener does; explorer.exe resolves only a packaged app's
//     protocol and opens a folder window for a plain one such as claude://.
//     Activation through the AUMID focuses a running single-instance app.
//   - darwin: open "<folder link>", or open -b <bundle id>.
//   - linux: xdg-open "<folder link>", or gtk-launch <desktop id>.
func (app DesktopApp) LaunchArgv(goos, folder string) (argv []string, folderPassed bool, err error) {
	mode := app.Launch[goos]
	if mode == "" || mode == LaunchNone {
		return nil, false, ErrDesktopUnavailable
	}
	if mode == LaunchFolder && folder != "" {
		if app.FolderURL == "" {
			return nil, false, ErrDesktopIncomplete
		}
		link := strings.Replace(app.FolderURL, "{folder}", escapeFolder(folder), 1)
		switch goos {
		case osWindows:
			return []string{"rundll32.exe", "url.dll,FileProtocolHandler", link}, true, nil
		case osDarwin:
			return []string{"open", link}, true, nil
		case osLinux:
			return []string{"xdg-open", link}, true, nil
		}
		return nil, false, ErrDesktopUnavailable
	}
	switch goos {
	case osWindows:
		if app.WindowsFamily == "" || app.WindowsAppID == "" {
			return nil, false, ErrDesktopIncomplete
		}
		return []string{"explorer.exe", `shell:AppsFolder\` + app.WindowsFamily + "!" + app.WindowsAppID}, false, nil
	case osDarwin:
		if app.MacBundleID == "" {
			return nil, false, ErrDesktopIncomplete
		}
		return []string{"open", "-b", app.MacBundleID}, false, nil
	case osLinux:
		if app.LinuxDesktopID == "" {
			return nil, false, ErrDesktopIncomplete
		}
		return []string{"gtk-launch", strings.TrimSuffix(app.LinuxDesktopID, ".desktop")}, false, nil
	}
	return nil, false, ErrDesktopUnavailable
}

// escapeFolder URL-encodes a folder for a folder link's query value:
// every reserved character, the path separators and the drive colon are
// percent-encoded, and a space is %20 rather than "+", which not every app
// decodes as a space. url.QueryUnescape returns the folder unchanged.
func escapeFolder(folder string) string {
	return strings.ReplaceAll(url.QueryEscape(folder), "+", "%20")
}
