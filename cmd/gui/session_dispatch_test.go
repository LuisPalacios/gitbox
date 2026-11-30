//go:build !gitboxserver

package main

import (
	"encoding/json"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// codeOf is the code the window receives for err.
func codeOf(err error) string { return toUserError(err).Code }

// The per-session API serves exactly the REMOTE and MIXED bindings, with the
// signatures of the default session's bindings (#378): SessionCall reaches
// nothing else, and the frontend's typed wrappers reuse the generated types.
func TestSessionAPIServesTheRemoteAndMixedBindings(t *testing.T) {
	want := map[string]bool{}
	for name, info := range methodClass {
		if info.Class != classLocal {
			want[name] = true
		}
	}
	api := reflect.TypeFor[*sessionAPI]()
	got := methodSet(api)
	for _, name := range sortedKeys(got) {
		if !want[name] {
			t.Errorf("sessionAPI.%s is not a REMOTE or MIXED row of methodClass", name)
		}
	}
	for _, name := range sortedKeys(want) {
		if !got[name] {
			t.Errorf("the %s binding %s has no sessionAPI method", methodClass[name].Class, name)
		}
		if !sessionMethods[name] {
			t.Errorf("SessionCall does not dispatch %s", name)
		}
	}
	if len(sessionMethods) != len(want) {
		t.Errorf("SessionCall dispatches %d methods, want %d", len(sessionMethods), len(want))
	}

	app := reflect.TypeFor[*App]()
	for _, name := range sortedKeys(want) {
		am, ok1 := app.MethodByName(name)
		sm, ok2 := api.MethodByName(name)
		if !ok1 || !ok2 {
			continue
		}
		// Both types carry their receiver first.
		at, st := am.Type, sm.Type
		same := at.NumIn() == st.NumIn() && at.NumOut() == st.NumOut()
		for i := 1; same && i < at.NumIn(); i++ {
			same = at.In(i) == st.In(i)
		}
		for i := 0; same && i < at.NumOut(); i++ {
			same = at.Out(i) == st.Out(i)
		}
		if !same {
			t.Errorf("App.%s is %v but sessionAPI.%s is %v", name, at, name, st)
		}
	}
}

// gatedRemote holds a call of GetConfig until the test releases it, then
// relays an event from the host, as a slow host would.
type gatedRemote struct {
	*RemoteBackend
	entered chan struct{}
	release chan struct{}
}

func (g *gatedRemote) GetConfig() (ConfigDTO, error) {
	close(g.entered)
	<-g.release
	raw, _ := json.Marshal(cloneDoneDTO{Source: "acct", Repo: "repo"})
	g.relayPayload("clone:done", Envelope[json.RawMessage]{EventMetadata: EventMetadata{Client: true}, Payload: raw})
	return ConfigDTO{Revision: 7}, nil
}

// dispatchApp is a local window whose client preferences give the local
// session and remote r1 periodic sync values of their own.
func dispatchApp(t *testing.T) (*App, *recordingSink, string) {
	t.Helper()
	path := seedConfig(t, "client.json", func(c *config.Config) {
		c.Global.PeriodicSync = "15m"
		c.Global.Local = &config.SessionPrefs{PeriodicSync: "30m"}
		c.Global.Remotes = []config.RemoteEntry{{Alias: "r1", PeriodicSync: "5m"}}
	})
	sink := &recordingSink{}
	a := newTestApp(withEvents(sink), withCfgPath(path))
	a.prefs = newFilePrefs(path)
	return a, sink, path
}

// A long call on session A completes there and emits there although the
// window switched to session B while it ran (#378, AC): its backend half
// runs on A's backend, its client half reads A's preferences, and A's host
// event reaches the window tagged with A.
func TestSessionCallKeepsItsSessionWhenTheWindowSwitches(t *testing.T) {
	a, sink, _ := dispatchApp(t)
	m := a.sessions()
	r := openRemoteSession(newRemoteEntry(a, "r1", false))
	gate := &gatedRemote{RemoteBackend: r.backend, entered: make(chan struct{}), release: make(chan struct{})}
	r.session.backend = gate
	if err := m.add(r.session); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenSession("remote:r1"); err != nil || a.activeSession() != r.session {
		t.Fatalf("showing remote:r1: %v, active %s", err, a.activeSession().id)
	}

	type result struct {
		out any
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := a.SessionCall("remote:r1", "GetConfig", nil)
		done <- result{out, err}
	}()
	<-gate.entered
	if _, err := a.OpenSession(localSessionID); err != nil || a.activeSession().id != localSessionID {
		t.Fatalf("switching to the local session: %v, active %s", err, a.activeSession().id)
	}
	close(gate.release)

	var res result
	select {
	case res = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the call on remote:r1 never completed")
	}
	if res.err != nil {
		t.Fatalf("the call on remote:r1 failed: %v", res.err)
	}
	dto, ok := res.out.(ConfigDTO)
	if !ok || dto.Revision != 7 {
		t.Fatalf("the call on remote:r1 returned %#v, want its backend's config", res.out)
	}
	if dto.Global.PeriodicSync != "5m" {
		t.Errorf("the config of remote:r1 carries periodic sync %q, want its own 5m, not the local session's", dto.Global.PeriodicSync)
	}
	events := sink.named("clone:done")
	if len(events) != 1 || events[0].meta.Session != "remote:r1" {
		t.Fatalf("clone:done events %+v, want one tagged remote:r1", events)
	}

	// Today's bindings still address the default session.
	if got := a.GetPeriodicSync(); got != "30m" {
		t.Errorf("GetPeriodicSync = %q, want the local session's 30m", got)
	}
	// The freshness choices are window bindings on the session on screen
	// (#436), as the pull plan choice is: SessionCall does not run them.
	if _, err := a.SessionCall(localSessionID, "GetPeriodicSync", []any{}); codeOf(err) != "session.not_dispatched" {
		t.Errorf("SessionCall(local, GetPeriodicSync) = %v, want session.not_dispatched", err)
	}
}

// SessionCall decodes the arguments into the method's parameters, refuses
// what it does not dispatch, and returns errors the window's formatter
// formats for the session of the call, whichever session the window shows.
func TestSessionCallArgumentsAndErrors(t *testing.T) {
	a, _, _ := dispatchApp(t)
	r := openRemoteSession(newRemoteEntry(a, "r1", false))
	if err := a.sessions().add(r.session); err != nil {
		t.Fatal(err)
	}

	if got, err := a.SessionCall(localSessionID, "GetOS", nil); err != nil || got != runtime.GOOS {
		t.Errorf("SessionCall(local, GetOS) = %v, %v; want %s", got, err, runtime.GOOS)
	}
	for _, method := range []string{"GetLanguage", "SessionCall", "Nope", "be"} {
		if _, err := a.SessionCall(localSessionID, method, nil); codeOf(err) != "session.not_dispatched" {
			t.Errorf("SessionCall(local, %s) = %v, want session.not_dispatched", method, err)
		}
	}
	if _, err := a.SessionCall("remote:gone", "GetConfig", nil); codeOf(err) != "session.closed" {
		t.Errorf("a call on a session that is not open = %v, want session.closed", err)
	}

	// A wrong count or type of arguments fails before the body runs.
	_, err := a.SessionCall(localSessionID, "GetRepoDetail", []any{"acct"})
	if err == nil {
		t.Fatal("GetRepoDetail with one argument ran")
	}
	if _, plain := a.formatError(err).(string); !plain || isWindowJSON(a.formatError(err)) {
		t.Errorf("a local call's error = %v, want the local session's plain message", a.formatError(err))
	}
	if _, err := a.SessionCall(localSessionID, "SetNestedScanDepth", []any{"deep"}); err == nil || codeOf(err) == "session.not_dispatched" {
		t.Errorf("SetNestedScanDepth with a string = %v, want a decoding error", err)
	}

	// A call on the remote session carries its code, though the window
	// shows the local session.
	_, err = a.SessionCall("remote:r1", "GetConfig", nil)
	if !codeIs(err, "not_connected") {
		t.Fatalf("a call on an unconnected remote = %v, want not_connected", err)
	}
	if !isWindowJSON(a.formatError(err)) {
		t.Errorf("the remote call's error = %v, want the JSON with its code", a.formatError(err))
	}
	if isWindowJSON(a.formatError(&remoteError{remoteNotConnected, "not connected to the remote"})) {
		t.Error("an error of today's bindings left the default local session's format")
	}
}

func isWindowJSON(v any) bool {
	var dto WindowErrorDTO
	text, ok := v.(string)
	return ok && json.Unmarshal([]byte(text), &dto) == nil && dto.Code != ""
}

// OpenSession opens a configured remote beside the default session as its
// owner, connects it and shows it; CloseSession ends it, its lifetime and
// its lock, and never closes the default session.
func TestOpenAndCloseASession(t *testing.T) {
	dial, dials, _ := pipeServer(t, contractConfig(t))
	a, _, path := dispatchApp(t)

	got, err := a.openSession("remote:r1", dial)
	if err != nil {
		t.Fatalf("opening remote:r1: %v", err)
	}
	if got.ID != "remote:r1" || got.Kind != "remote" || got.Alias != "r1" || got.Capabilities != remoteCapabilities {
		t.Errorf("opened %+v, want remote:r1 with the remote capabilities", got)
	}
	if a.activeSession().id != "remote:r1" || a.sessions().defaultSession().id != localSessionID {
		t.Errorf("active %s, default %s; want remote:r1 shown beside the local default", a.activeSession().id, a.sessions().defaultSession().id)
	}
	s, _ := a.sessions().session("remote:r1")
	deadline := time.Now().Add(10 * time.Second)
	for s.remote.info().State != remoteConnected {
		if time.Now().After(deadline) {
			t.Fatalf("remote:r1 stayed %s", s.remote.info().State)
		}
		time.Sleep(10 * time.Millisecond)
	}
	list := a.ListSessions()
	if len(list) != 2 || list[0].ID != localSessionID || list[0].Kind != "local" || list[0].State != remoteConnected ||
		list[0].Capabilities != localCapabilities || list[1].ID != "remote:r1" || list[1].State != remoteConnected {
		t.Fatalf("ListSessions = %+v", list)
	}
	if out, err := a.SessionCall("remote:r1", "GetConfigPath", nil); err != nil || out == "" {
		t.Errorf("SessionCall(remote:r1, GetConfigPath) = %v, %v", out, err)
	}
	if open, st := config.WindowOpen(config.WindowsDir(path), "r1"); !open || st.Owner != a.presenceOwner() {
		t.Errorf("remote:r1 presence open=%v %+v, want held by this window", open, st)
	}

	// Opening it again shows the same session; another window cannot.
	if _, err := a.openSession("remote:r1", dial); err != nil || dials() != 1 {
		t.Errorf("reopening remote:r1: %v after %d dials, want the open session", err, dials())
	}
	other := newTestApp(withCfgPath(path))
	other.prefs = newFilePrefs(path)
	if _, err := other.openSession("remote:r1", dial); codeOf(err) != "session.owned_elsewhere" {
		t.Errorf("another window opening remote:r1 = %v, want session.owned_elsewhere", err)
	}

	for id, code := range map[string]string{"remote:nope": "remote.unknown_alias", "bogus": "session.unknown", "remote:": "session.unknown"} {
		if _, err := a.openSession(id, dial); codeOf(err) != code {
			t.Errorf("opening %q = %v, want %s", id, err, code)
		}
	}

	if err := a.CloseSession(localSessionID); codeOf(err) != "session.pinned" {
		t.Errorf("closing the default session = %v, want session.pinned", err)
	}
	// A window without tabs closes the session for good; the main window
	// keeps its closed tab alive for a while (session_multi_test.go).
	a.windowMode = "remote"
	if err := a.CloseSession("remote:r1"); err != nil {
		t.Fatal(err)
	}
	if s.lifetime().Err() == nil {
		t.Error("closing remote:r1 left its lifetime running")
	}
	if _, open := a.sessions().session("remote:r1"); open || a.activeSession().id != localSessionID || len(a.ListSessions()) != 1 {
		t.Errorf("after closing remote:r1: sessions %+v, active %s", a.ListSessions(), a.activeSession().id)
	}
	if open, _ := config.WindowOpen(config.WindowsDir(path), "r1"); open {
		t.Error("closing remote:r1 kept its owner lock")
	}
	if _, err := a.SessionCall("remote:r1", "GetConfigPath", nil); codeOf(err) != "session.closed" {
		t.Errorf("a call on the closed session = %v, want session.closed", err)
	}
	if err := a.CloseSession("remote:r1"); err != nil {
		t.Errorf("closing a closed session = %v, want nothing", err)
	}
}

// A remote saved as user@host (#485) opens as remote:<user@host>, connects
// and holds its presence under that alias, which names its files.
func TestOpenAUserAtHostSession(t *testing.T) {
	dial, _, _ := pipeServer(t, contractConfig(t))
	path := seedConfig(t, "client.json", func(c *config.Config) {
		c.Global.Remotes = []config.RemoteEntry{{Alias: "me@r1"}}
	})
	a := newTestApp(withEvents(&recordingSink{}), withCfgPath(path))
	a.prefs = newFilePrefs(path)

	got, err := a.openSession("remote:me@r1", dial)
	if err != nil {
		t.Fatalf("opening remote:me@r1: %v", err)
	}
	if got.ID != "remote:me@r1" || got.Alias != "me@r1" {
		t.Errorf("opened %+v, want remote:me@r1", got)
	}
	s, _ := a.sessions().session("remote:me@r1")
	deadline := time.Now().Add(10 * time.Second)
	for s.remote.info().State != remoteConnected {
		if time.Now().After(deadline) {
			t.Fatalf("remote:me@r1 stayed %s", s.remote.info().State)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if open, st := config.WindowOpen(config.WindowsDir(path), "me@r1"); !open || st.Owner != a.presenceOwner() {
		t.Errorf("remote:me@r1 presence open=%v %+v, want held by this window", open, st)
	}
	for _, id := range []string{"remote:a@b@r1", "remote:@r1", "remote:me@"} {
		if _, err := a.openSession(id, dial); codeOf(err) != "session.unknown" {
			t.Errorf("opening %q = %v, want session.unknown", id, err)
		}
	}
	a.windowMode = "remote"
	if err := a.CloseSession("remote:me@r1"); err != nil {
		t.Fatal(err)
	}
	if open, _ := config.WindowOpen(config.WindowsDir(path), "me@r1"); open {
		t.Error("closing remote:me@r1 kept its owner lock")
	}
}

// A session whose lifetime ended refuses calls that come after it.
func TestSessionCallRefusesAClosedLifetime(t *testing.T) {
	a, _, _ := dispatchApp(t)
	r := openRemoteSession(newRemoteEntry(a, "r1", false))
	if err := a.sessions().add(r.session); err != nil {
		t.Fatal(err)
	}
	r.session.endLifetime()
	_, err := a.SessionCall("remote:r1", "GetConfig", nil)
	if codeOf(err) != "session.closed" || !isWindowJSON(a.formatError(err)) {
		t.Errorf("a call after the session's lifetime = %v (%v), want session.closed in the remote format", err, a.formatError(err))
	}
}

// The view of the sessions is a preference of this computer (#391):
// SetViewMode saves global.session_view and leaves every other key alone.
// Tabs and pill switch at once; a change to or from separate windows waits
// for the next launch, and GetViewMode tells the two apart.
func TestSetViewMode(t *testing.T) {
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.Theme = "dark"
		c.Global.Remotes = []config.RemoteEntry{{Alias: "box", PeriodicSync: "5m"}}
	})
	a := newTestApp(withCfgPath(path))
	a.prefs = newFilePrefs(path)
	sink := &recordingSink{}
	a.events = sink
	saved := func() string { return loadConfig(t, path).Global.SessionView }
	if got := a.GetViewMode(); got != (ViewModeDTO{Mode: viewTabs, Saved: viewTabs}) {
		t.Fatalf("a fresh window = %+v, want tabs", got)
	}
	// emits is the session:view the window has heard after each change: one
	// per change of the view on screen, untagged, since the view belongs to
	// the window, not to one of its sessions (#390). Windows only saves.
	for _, c := range []struct {
		mode, disk string
		want       ViewModeDTO
		emits      []string
	}{
		{viewPill, "pill", ViewModeDTO{Mode: viewPill, Saved: viewPill}, []string{viewPill}},
		{viewWindows, "windows", ViewModeDTO{Mode: viewPill, Saved: viewWindows}, []string{viewPill}},
		{viewTabs, "", ViewModeDTO{Mode: viewTabs, Saved: viewTabs}, []string{viewPill, viewTabs}},
		{viewPill, "pill", ViewModeDTO{Mode: viewPill, Saved: viewPill}, []string{viewPill, viewTabs, viewPill}},
		{viewPill, "pill", ViewModeDTO{Mode: viewPill, Saved: viewPill}, []string{viewPill, viewTabs, viewPill}},
	} {
		if err := a.SetViewMode(c.mode); err != nil {
			t.Fatalf("SetViewMode(%s) = %v", c.mode, err)
		}
		if got := saved(); got != c.disk {
			t.Errorf("after SetViewMode(%s) session_view = %q, want %q", c.mode, got, c.disk)
		}
		if got := a.GetViewMode(); got != c.want {
			t.Errorf("after SetViewMode(%s) GetViewMode = %+v, want %+v", c.mode, got, c.want)
		}
		if !a.multiSession() {
			t.Errorf("after SetViewMode(%s) the window launched with tabs lost them", c.mode)
		}
		var heard []string
		for _, e := range sink.named("session:view") {
			if e.meta.Session != "" || len(e.args) != 1 {
				t.Fatalf("session:view = %+v, want one untagged mode", e)
			}
			heard = append(heard, e.args[0].(string))
		}
		if !slices.Equal(heard, c.emits) {
			t.Errorf("after SetViewMode(%s) session:view = %v, want %v", c.mode, heard, c.emits)
		}
	}
	if err := a.SetViewMode("compact"); codeOf(err) != "session.unknown_view_mode" || saved() != "pill" || a.sessionView() != viewPill {
		t.Errorf("SetViewMode(compact) = %v, saved %q, shown %q; want a refusal that keeps pill", err, saved(), a.sessionView())
	}
	if n := len(sink.named("session:view")); n != 3 {
		t.Errorf("a refused mode emitted session:view (%d events)", n)
	}
	got := loadConfig(t, path).Global
	if got.Theme != "dark" || len(got.Remotes) != 1 || got.Remotes[0].PeriodicSync != "5m" {
		t.Errorf("the view mode changed other keys: theme %q, remotes %+v", got.Theme, got.Remotes)
	}
}
