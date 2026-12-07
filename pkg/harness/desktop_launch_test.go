package harness

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// The catalog's two apps give the recorded launch on every OS: ChatGPT
// and Claude Desktop take the folder on Windows and macOS; Claude Desktop
// only opens on Linux.
func TestLaunchArgvCatalogRows(t *testing.T) {
	chat, ok := DesktopAppByName("ChatGPT")
	if !ok {
		t.Fatal("no ChatGPT row")
	}
	claude, ok := DesktopAppByName("Claude Desktop")
	if !ok {
		t.Fatal("no Claude Desktop row")
	}
	if _, ok := DesktopAppByName("Claude Code"); ok {
		t.Error("a command-line tool is a desktop row")
	}
	folder := `C:\src\app`
	cases := []struct {
		app    DesktopApp
		goos   string
		argv   []string
		passed bool
		err    error
	}{
		{chat, osWindows, []string{"rundll32.exe", "url.dll,FileProtocolHandler", "codex://threads/new?path=" + escapeFolder(folder)}, true, nil},
		{chat, osDarwin, []string{"open", "codex://threads/new?path=" + escapeFolder(folder)}, true, nil},
		// ChatGPT has no Linux desktop entry: open mode has nothing to start.
		{chat, osLinux, nil, false, ErrDesktopIncomplete},
		{claude, osWindows, []string{"rundll32.exe", "url.dll,FileProtocolHandler", "claude://code/new?folder=" + escapeFolder(folder)}, true, nil},
		{claude, osDarwin, []string{"open", "claude://code/new?folder=" + escapeFolder(folder)}, true, nil},
		{claude, osLinux, []string{"gtk-launch", "claude-desktop"}, false, nil},
		{claude, "plan9", nil, false, ErrDesktopUnavailable},
	}
	for _, c := range cases {
		argv, passed, err := c.app.LaunchArgv(c.goos, folder)
		if !errors.Is(err, c.err) || passed != c.passed || !reflect.DeepEqual(argv, c.argv) {
			t.Errorf("%s on %s = %q, %v, %v; want %q, %v, %v", c.app.Name, c.goos, argv, passed, err, c.argv, c.passed, c.err)
		}
	}
}

// Folder mode on every OS, open mode in place of folder mode when no folder
// is given, and the refusals of a row that cannot launch.
func TestLaunchArgvModes(t *testing.T) {
	app := DesktopApp{
		Name: "Acme", WindowsFamily: "Acme.App_abcdefghjk123", WindowsAppID: "App",
		MacBundleID: "com.acme.app", LinuxDesktopID: "acme.desktop",
		FolderURL: "acme://open?dir={folder}",
		Launch:    map[string]string{osWindows: LaunchFolder, osDarwin: LaunchFolder, osLinux: LaunchFolder},
	}
	for goos, opener := range map[string][]string{osWindows: {"rundll32.exe", "url.dll,FileProtocolHandler"}, osDarwin: {"open"}, osLinux: {"xdg-open"}} {
		argv, passed, err := app.LaunchArgv(goos, "/src/a b")
		if err != nil || !passed || !reflect.DeepEqual(argv, append(opener, "acme://open?dir=%2Fsrc%2Fa%20b")) {
			t.Errorf("folder mode on %s = %q, %v, %v", goos, argv, passed, err)
		}
		if _, passed, err := app.LaunchArgv(goos, ""); err != nil || passed {
			t.Errorf("folder mode with no folder on %s = %v, %v; want open mode", goos, passed, err)
		}
	}

	none := app
	none.Launch = map[string]string{osDarwin: LaunchNone}
	if _, _, err := none.LaunchArgv(osDarwin, "/x"); !errors.Is(err, ErrDesktopUnavailable) {
		t.Errorf("mode none = %v", err)
	}
	if _, _, err := none.LaunchArgv(osLinux, "/x"); !errors.Is(err, ErrDesktopUnavailable) {
		t.Errorf("no mode = %v", err)
	}
	noLink := app
	noLink.FolderURL = ""
	if _, _, err := noLink.LaunchArgv(osWindows, "/x"); !errors.Is(err, ErrDesktopIncomplete) {
		t.Errorf("folder mode with no link = %v", err)
	}
	noKeys := DesktopApp{Name: "Bare", Launch: map[string]string{osWindows: LaunchOpen, osDarwin: LaunchOpen, osLinux: LaunchOpen}}
	for _, goos := range []string{osWindows, osDarwin, osLinux} {
		if _, _, err := noKeys.LaunchArgv(goos, "/x"); !errors.Is(err, ErrDesktopIncomplete) {
			t.Errorf("open mode with no key on %s = %v", goos, err)
		}
	}
}

// The encoded folder decodes back to the exact absolute folder, and nothing
// in it can end the query value or start another parameter.
func TestEscapeFolderRoundTrips(t *testing.T) {
	for _, folder := range []string{
		`C:\x y\#z`,
		`C:\Users\me\src\a&b=c?d`,
		"/Users/me/src/a+b c%20d",
		"/home/me/año/ñu",
		`\\server\share\repo`,
	} {
		enc := escapeFolder(folder)
		if strings.ContainsAny(enc, " #&?=+/\\:") {
			t.Errorf("escapeFolder(%q) = %q keeps a reserved character", folder, enc)
		}
		got, err := url.QueryUnescape(enc)
		if err != nil || got != folder {
			t.Errorf("QueryUnescape(escapeFolder(%q)) = %q, %v", folder, got, err)
		}
	}
}
