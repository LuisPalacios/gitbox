package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/diag"
)

// headlessShell hosts a session without a window, as the server will
// (#372): its own event stream and sink, no diagnostics, never read-only.
type headlessShell struct {
	stream eventStream
	sink   recordingSink
}

func (h *headlessShell) operationStream() *eventStream { return &h.stream }
func (h *headlessShell) transport() EventSink          { return &h.sink }
func (h *headlessShell) newOperation() eventOperation  { return startOperation(h) }
func (h *headlessShell) bumpEventRevision(revision *uint64) {
	h.stream.bumpRevision(revision)
}
func (h *headlessShell) recordActivity(diag.OperationCode, time.Time, time.Time, *int, string, error) {
}
func (h *headlessShell) isReadOnly() bool     { return false }
func (h *headlessShell) fetchAllRepos() error { return nil }

// TestSessionRunsOnAHeadlessShell: a session saves and publishes through its
// shell alone. With a headless shell in place of the App, the revision bump
// and the events land on the shell's stream, and the App's stream and sink
// see nothing.
func TestSessionRunsOnAHeadlessShell(t *testing.T) {
	a := windowOn(t, seedConfig(t, "gitbox.json", nil))
	window := &recordingSink{}
	a.events = window
	h := &headlessShell{}
	s := a.localSession
	s.shell = h

	if _, err := s.commitConfig(func(cfg *config.Config) error {
		cfg.Global.NestedScanDepth = 4
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.publishNetworkState()
	s.publishReconcile(emptyReconcile(""))

	if s.configRevision == 0 || h.stream.revision != s.configRevision {
		t.Errorf("save stamped revision %d on the shell, session at %d", h.stream.revision, s.configRevision)
	}
	for _, name := range []string{"network:state", "reconcile:done"} {
		got := h.sink.named(name)
		if len(got) != 1 || got[0].meta.ConfigRevision != s.configRevision {
			t.Errorf("%s on the headless shell = %+v, want one at revision %d", name, got, s.configRevision)
		}
	}
	if len(window.events) != 0 || a.eventStream.revision != 0 {
		t.Errorf("the session reached the App: events %+v, revision %d", window.events, a.eventStream.revision)
	}
}

// sessionWailsImports reports whether src declares a method on localSession,
// and the Wails packages it imports.
func sessionWailsImports(t *testing.T, name string, src []byte) (session bool, wails []string) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(path, "github.com/wailsapp/") {
			wails = append(wails, path)
		}
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		recv := fn.Recv.List[0].Type
		if star, ok := recv.(*ast.StarExpr); ok {
			recv = star.X
		}
		if id, ok := recv.(*ast.Ident); ok && id.Name == "localSession" {
			session = true
		}
	}
	return session, wails
}

// TestSessionFilesDoNotImportWails: session code reaches the window only
// through its shell (#371). A file that declares a localSession method, or
// that sessionFiles lists, imports no Wails package; the dialogs and window
// calls it would need live in shell.go. The parser ignores build
// constraints, so tagged files are checked too.
func TestSessionFilesDoNotImportWails(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		session, wails := sessionWailsImports(t, name, src)
		if !session && !slices.Contains(sessionFiles, name) {
			continue
		}
		checked++
		if len(wails) > 0 {
			t.Errorf("%s holds session code but imports %s: call the shell, or move the Wails call to shell.go", name, strings.Join(wails, ", "))
		}
	}
	if checked < len(sessionFiles) {
		t.Errorf("checked %d session files, want at least the %d in sessionFiles", checked, len(sessionFiles))
	}

	// The check finds a session method beside a Wails import, and leaves a
	// window-only file alone.
	for _, c := range []struct {
		src           string
		session, flag bool
	}{
		{"package main\nimport wailsrt \"github.com/wailsapp/wails/v2/pkg/runtime\"\nfunc (s *localSession) x() { _ = wailsrt.Quit }\n", true, true},
		{"package main\nimport wailsrt \"github.com/wailsapp/wails/v2/pkg/runtime\"\nfunc (a *App) x() { wailsrt.Quit(a.ctx) }\n", false, true},
		{"package main\nimport \"errors\"\nfunc (s localSession) x() error { return errors.ErrUnsupported }\n", true, false},
	} {
		session, wails := sessionWailsImports(t, "fixture.go", []byte(c.src))
		if session != c.session || (len(wails) > 0) != c.flag {
			t.Errorf("fixture %q: session=%v wails=%v, want session=%v wails=%v", c.src, session, wails, c.session, c.flag)
		}
	}
}
