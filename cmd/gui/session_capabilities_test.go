package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// TestSessionCapabilitiesOfEachKind lists the capability set of each
// session kind (#376). A local session offers everything but the ssh
// launches; a remote session offers only those. A RemoteBackend a test sets
// in place of the session's own counts as a remote session, as the window
// check it replaces did.
func TestSessionCapabilitiesOfEachKind(t *testing.T) {
	want := map[sessionKind]SessionCapabilities{
		sessionLocal: {
			FileManager:      true,
			LocalEditor:      true,
			FolderPicker:     true,
			GCM:              true,
			Autostart:        true,
			Recipes:          true,
			Diagnostics:      true,
			AllCalls:         true,
			UpdateCheck:      true,
			SharedPrefs:      true,
			SavesLayout:      true,
			SSHLaunch:        false,
			TerminalProfiles: true,
			AITools:          true,
		},
		sessionRemote: {
			FileManager:      false,
			LocalEditor:      false,
			FolderPicker:     false,
			GCM:              false,
			Autostart:        false,
			Recipes:          false,
			Diagnostics:      false,
			AllCalls:         false,
			UpdateCheck:      false,
			SharedPrefs:      false,
			SavesLayout:      false,
			SSHLaunch:        true,
			TerminalProfiles: false,
			AITools:          false,
		},
	}

	a := newTestApp()
	launched := NewApp()
	launched.remote = newRemoteSession(launched, "my-server")
	seam := newTestApp(withBackend(&RemoteBackend{}))
	cases := []struct {
		name string
		s    *managedSession
		kind sessionKind
	}{
		{"local window", a.activeSession(), sessionLocal},
		{"remote beside it", openRemoteSession(newRemoteEntry(a, "r1", false)).session, sessionRemote},
		{"--remote window", launched.activeSession(), sessionRemote},
		{"test RemoteBackend", seam.activeSession(), sessionRemote},
	}
	for _, c := range cases {
		if got := c.s.kind(); got != c.kind {
			t.Errorf("%s: kind = %d, want %d", c.name, got, c.kind)
		}
		if got := c.s.capabilities(); got != want[c.kind] {
			t.Errorf("%s: capabilities = %+v, want %+v", c.name, got, want[c.kind])
		}
	}
	if a.capabilities() != want[sessionLocal] || launched.capabilities() != want[sessionRemote] {
		t.Error("the window's capabilities are not those of the session it shows")
	}
}

// TestErrorFormattingFollowsTheSessionOfTheCall: a call's error is
// formatted by its session, not by the window process (#376). A remote
// session's carries its code as JSON text; a local session's is its plain
// message, also in a process whose window shows another kind.
func TestErrorFormattingFollowsTheSessionOfTheCall(t *testing.T) {
	refused := &remoteError{remoteNotConnected, "not connected to the remote"}
	isJSON := func(v any) (WindowErrorDTO, bool) {
		var dto WindowErrorDTO
		text, ok := v.(string)
		return dto, ok && json.Unmarshal([]byte(text), &dto) == nil
	}

	a := newTestApp()
	r := openRemoteSession(newRemoteEntry(a, "r1", false))
	if err := a.sessions().add(r.session); err != nil {
		t.Fatal(err)
	}
	if dto, ok := isJSON(r.session.formatError(refused)); !ok || dto.Code == "" {
		t.Errorf("remote session's error = %v, want the JSON DTO with its code", r.session.formatError(refused))
	}
	local := a.activeSession()
	if _, ok := isJSON(local.formatError(refused)); ok {
		t.Errorf("local session's error = %v, want its plain message", local.formatError(refused))
	}
	if got, want := a.formatError(refused), local.formatError(refused); got != want {
		t.Errorf("window formatter = %v, want the active local session's %v", got, want)
	}

	win := NewApp()
	win.remote = newRemoteSession(win, "my-server")
	if dto, ok := isJSON(win.formatError(refused)); !ok || dto.Code == "" {
		t.Errorf("--remote window's error = %v, want the JSON DTO with its code", win.formatError(refused))
	}
}

// windowKindChecks lists, in src, what asks the kind of window process
// instead of the session: a call of remoteWindow or refuseInRemote, or a
// comparison of windowMode with "remote".
func windowKindChecks(t *testing.T, name string, src []byte) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "remoteWindow" || sel.Sel.Name == "refuseInRemote") {
				found = append(found, fset.Position(n.Pos()).String()+" calls "+sel.Sel.Name)
			}
		case *ast.BinaryExpr:
			if n.Op != token.EQL && n.Op != token.NEQ {
				break
			}
			for _, pair := range [][2]ast.Expr{{n.X, n.Y}, {n.Y, n.X}} {
				sel, ok := pair[0].(*ast.SelectorExpr)
				lit, isLit := pair[1].(*ast.BasicLit)
				if ok && isLit && sel.Sel.Name == "windowMode" && lit.Kind == token.STRING {
					if v, _ := strconv.Unquote(lit.Value); v == "remote" {
						found = append(found, fset.Position(n.Pos()).String()+" compares windowMode with \"remote\"")
					}
				}
			}
		}
		return true
	})
	return found
}

// TestNoWindowKindCheckOutsideTheSessionLayer: a binding asks the
// capabilities of its session (#376), never whether the process is a
// remote window.
func TestNoWindowKindCheckOutsideTheSessionLayer(t *testing.T) {
	files := goSources(t, "*.go")
	scanned := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src := readSource(t, name)
		scanned++
		if found := windowKindChecks(t, name, src); len(found) > 0 {
			t.Errorf("%s asks the window kind:\n%s", name, strings.Join(found, "\n"))
		}
	}
	if scanned < 50 {
		t.Fatalf("scanned %d files: the glob is broken", scanned)
	}

	bad := []byte(`package main

func (a *App) one() bool { return a.remoteWindow() }
func (a *App) two() error { return a.refuseInRemote() }
func (a *App) three() bool { return "remote" != a.windowMode }
func (a *App) fine() bool { return a.windowMode == "" || a.capabilities().SSHLaunch }
`)
	found := windowKindChecks(t, "fixture.go", bad)
	if len(found) != 3 || !strings.Contains(found[0], "remoteWindow") ||
		!strings.Contains(found[1], "refuseInRemote") || !strings.Contains(found[2], "windowMode") {
		t.Errorf("fixture: want remoteWindow, refuseInRemote and windowMode, got %q", found)
	}
}
