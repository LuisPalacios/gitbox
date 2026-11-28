package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A manager with two sessions resolves each one's own backend and event
// stream (#375): the local session, launched with no flag, keeps the
// window's stream and its default tag; a remote session opened beside it
// numbers its events on a stream of its own, tagged with its id, and its
// relayed events too.
func TestSessionManagerResolvesEachSessionsBackendAndStream(t *testing.T) {
	sink := &recordingSink{}
	a := newTestApp(withEvents(sink))
	m := a.sessions()
	local := m.activeSession()
	if local.id != localSessionID || local.local != a.localSession || local.remote != nil {
		t.Fatalf("a window with no flag opened %+v, want the local session", local)
	}

	r := openRemoteSession(newRemoteEntry(a, "r1", false))
	if err := m.add(r.session); err != nil {
		t.Fatal(err)
	}
	if err := m.add(newRemoteEntry(a, "r1", false)); err == nil {
		t.Error("a second session of remote:r1 opened: one connection per host")
	}
	remote, ok := m.session(remoteSessionID("r1"))
	if !ok || remote.remote != r {
		t.Fatalf("session remote:r1 = %+v, want the one opened", remote)
	}
	if got := m.list(); len(got) != 2 || got[0] != local || got[1] != remote {
		t.Fatalf("sessions = %+v, want local then remote:r1", got)
	}

	// Each session resolves its own backend; the window still shows the
	// one it was launched for.
	if b, ok := local.be().(localBackend); !ok || b.s != a.localSession {
		t.Errorf("local backend = %T, want the window's local session", local.be())
	}
	if remote.be() != Backend(r.backend) {
		t.Errorf("remote backend = %T, want the session's RemoteBackend", remote.be())
	}
	if b, ok := a.be().(localBackend); !ok || b.s != a.localSession || a.activeRemote() != nil || a.activeAlias() != "" {
		t.Errorf("the window resolves %T, remote %v, alias %q; want its local session", a.be(), a.activeRemote(), a.activeAlias())
	}

	// Each session resolves its own stream.
	if local.operationStream() != &a.eventStream {
		t.Error("the local session left the window's stream")
	}
	if s := remote.operationStream(); s == &a.eventStream || s.session != "remote:r1" {
		t.Errorf("remote stream = %p tagged %q, want its own tagged remote:r1", s, s.session)
	}

	emit(a.newOperation(), "status:updated", []StatusResult{})
	emit(remote.newOperation(), "remote:state", RemoteStateDTO{State: remoteConnecting, Alias: "r1"})
	r.log.Printf("connect: r1")
	raw, _ := json.Marshal(cloneDoneDTO{Source: "acct", Repo: "repo", Error: "failed"})
	r.backend.relayPayload("clone:done", Envelope[json.RawMessage]{EventMetadata: EventMetadata{Client: true}, Payload: raw})
	emit(local.newOperation(), "status:updated", []StatusResult{})

	want := []struct {
		name    string
		session string
		seq     uint64
	}{
		{"status:updated", "", 1},
		{"remote:state", "remote:r1", 1},
		{"remote:log", "remote:r1", 2},
		{"clone:done", "remote:r1", 3},
		{"status:updated", "", 2},
	}
	sink.mu.Lock()
	got := append([]recordedEvent(nil), sink.events...)
	sink.mu.Unlock()
	if len(got) != len(want) {
		t.Fatalf("%d events reached the window, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if e := got[i]; e.name != w.name || e.meta.Session != w.session || e.meta.Sequence != w.seq {
			t.Errorf("event %d = %s session %q seq %d, want %s session %q seq %d",
				i, e.name, e.meta.Session, e.meta.Sequence, w.name, w.session, w.seq)
		}
	}
}

// A window launched with --remote <alias> holds that remote's session as
// its only one, the default: it resolves the session's RemoteBackend and
// numbers its events on the window's stream, untagged, as before. A second
// remote opened beside it gets its own backend and stream.
func TestSessionManagerOpensTheLaunchedRemote(t *testing.T) {
	a := newTestApp(withWindowMode("remote"))
	a.remote = newRemoteSession(a, "r0")
	m := a.sessions()
	if got := m.list(); len(got) != 1 || got[0].id != "remote:r0" || got[0].remote != a.remote {
		t.Fatalf("sessions = %+v, want only remote:r0", got)
	}
	if a.be() != Backend(a.remote.backend) || a.activeRemote() != a.remote || a.activeAlias() != "r0" {
		t.Fatalf("the window resolves %T, remote %p, alias %q; want remote:r0", a.be(), a.activeRemote(), a.activeAlias())
	}
	if s := a.activeSession().operationStream(); s != &a.eventStream || a.remote.backend.session != "" {
		t.Errorf("the launched remote left the window's stream or its default tag (%q)", a.remote.backend.session)
	}

	other := openRemoteSession(newRemoteEntry(a, "r2", false))
	if err := m.add(other.session); err != nil {
		t.Fatal(err)
	}
	if other.session.be() == a.be() || other.session.operationStream() == &a.eventStream {
		t.Error("the second remote shares the first one's backend or stream")
	}
	if other.backend.session != "remote:r2" || a.activeAlias() != "r0" {
		t.Errorf("second remote tags %q, window shows %q; want remote:r2 and r0", other.backend.session, a.activeAlias())
	}
}

// launchReads lists the reads of the launch fields App.remote and
// App.backend in src outside newSessionManager. A write is a launch flag;
// a read must look the session up instead (activeRemote, be).
func launchReads(t *testing.T, name string, src []byte) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	isApp := func(e ast.Expr) bool {
		star, ok := e.(*ast.StarExpr)
		if !ok {
			return false
		}
		id, ok := star.X.(*ast.Ident)
		return ok && id.Name == "App"
	}
	var found []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name.Name == "newSessionManager" {
			continue
		}
		apps := map[string]bool{}
		var fields []*ast.Field
		if fn.Recv != nil {
			fields = append(fields, fn.Recv.List...)
		}
		fields = append(fields, fn.Type.Params.List...)
		for _, f := range fields {
			if isApp(f.Type) {
				for _, n := range f.Names {
					apps[n.Name] = true
				}
			}
		}
		writes := map[ast.Expr]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok {
				for i, lhs := range as.Lhs {
					writes[lhs] = true
					if i < len(as.Rhs) {
						if call, ok := as.Rhs[i].(*ast.CallExpr); ok {
							if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "NewApp" {
								if l, ok := lhs.(*ast.Ident); ok {
									apps[l.Name] = true
								}
							}
						}
					}
				}
			}
			return true
		})
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || writes[sel] || (sel.Sel.Name != "remote" && sel.Sel.Name != "backend") {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && apps[id.Name] {
				found = append(found, fset.Position(sel.Pos()).String()+": "+fn.Name.Name+" reads "+id.Name+"."+sel.Sel.Name)
			}
			return true
		})
	}
	return found
}

// TestOnlyTheManagerReadsTheLaunchFields: App.remote and App.backend are
// what the process was launched for, and only the session manager reads
// them, when it builds the sessions (#375). Everything else resolves the
// session through the manager, under its lock.
func TestOnlyTheManagerReadsTheLaunchFields(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		scanned++
		if found := launchReads(t, name, src); len(found) > 0 {
			t.Errorf("%s reads a launch field:\n%s", name, strings.Join(found, "\n"))
		}
	}
	if scanned < 50 {
		t.Fatalf("scanned %d files: the glob is broken", scanned)
	}

	bad := []byte(`package main

func (a *App) direct() bool { return a.remote != nil }
func viaParam(app *App) Backend { return app.backend }
func launch() { app := NewApp(); app.remote = nil; _ = app.remote.alias }
func (a *App) write() { a.remote = nil; a.backend = nil }
func (s *remoteSession) other() { _ = s.backend }
func newSessionManager(a *App) { _ = a.remote; _ = a.backend }
`)
	found := launchReads(t, "fixture.go", bad)
	if len(found) != 3 || !strings.Contains(found[0], "direct reads a.remote") ||
		!strings.Contains(found[1], "viaParam reads app.backend") || !strings.Contains(found[2], "launch reads app.remote") {
		t.Errorf("fixture: want direct, viaParam and launch, got %q", found)
	}
}
