package main

import (
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// fleetEvery is the interval the fleet checks of a session run at.
func fleetEvery(s *managedSession) time.Duration {
	r := s.scheduler()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fleetEvery
}

// Each session runs its fleet checks at its own interval, or at the general
// one when it has none; the Settings setters change only the session the
// window shows, and the values survive a restart (#385).
func TestSessionPrefsPerSession(t *testing.T) {
	path := seedConfig(t, "gitbox.json", func(c *config.Config) {
		c.Global.PeriodicSync = "15m"
		c.Global.Remotes = []config.RemoteEntry{{Alias: "r1", PeriodicSync: "30m"}, {Alias: "r2"}}
	})
	a := newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded())
	m := a.sessions()
	local := m.activeSession()
	for _, alias := range []string{"r1", "r2"} {
		if err := m.add(openRemoteSession(newRemoteEntry(a, alias, false)).session); err != nil {
			t.Fatal(err)
		}
	}
	r1, _ := m.session(remoteSessionID("r1"))
	r2, _ := m.session(remoteSessionID("r2"))

	// Without values of its own, the local session reads the general ones.
	if got := a.GetPeriodicSync(); got != "15m" {
		t.Errorf("GetPeriodicSync without a local value = %q, want the general 15m", got)
	}
	a.syncTaskInterval()
	if l, one, two := fleetEvery(local), fleetEvery(r1), fleetEvery(r2); l != 15*time.Minute || one != 30*time.Minute || two != 15*time.Minute {
		t.Errorf("intervals local %v, r1 %v, r2 %v; want 15m, 30m (its own), 15m", l, one, two)
	}

	if err := a.SetPeriodicSync("off"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetShowPullPlan("on"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetCollapsed(config.CollapsedState{Sidebar: true}); err != nil {
		t.Fatal(err)
	}
	if l, one, two := fleetEvery(local), fleetEvery(r1), fleetEvery(r2); l != 0 || one != 30*time.Minute || two != 15*time.Minute {
		t.Errorf("after SetPeriodicSync(off): local %v, r1 %v, r2 %v; want off, 30m, 15m", l, one, two)
	}

	g := loadConfig(t, path).Global
	if g.Local == nil || g.Local.PeriodicSync != "off" || g.Local.ShowPullPlan != "on" || g.Local.SidebarCollapsed == nil || !*g.Local.SidebarCollapsed {
		t.Errorf("global.local = %+v, want off, on and the rail folded", g.Local)
	}
	if g.PeriodicSync != "15m" || g.ShowPullPlan != nil || (g.Collapsed != nil && g.Collapsed.Sidebar) {
		t.Errorf("general values changed: sync %q, plan %v, collapsed %+v", g.PeriodicSync, g.ShowPullPlan, g.Collapsed)
	}
	if r := g.Remotes; r[0].PeriodicSync != "30m" || r[0].ShowPullPlan != "" || r[0].SidebarCollapsed != nil ||
		r[1].PeriodicSync != "" || r[1].ShowPullPlan != "" || r[1].SidebarCollapsed != nil {
		t.Errorf("remote entries changed: %+v", r)
	}

	// A restart reads the local session's values back, and the window's
	// config shows what the session resolves to.
	again := newTestApp(withCfg(loadConfig(t, path)), withCfgPath(path), withCfgLoaded())
	if got := again.GetPeriodicSync(); got != "off" {
		t.Errorf("GetPeriodicSync after a restart = %q, want off", got)
	}
	dto, err := again.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if dto.Global.PeriodicSync != "" || dto.Global.ShowPullPlan == nil || !*dto.Global.ShowPullPlan ||
		dto.Global.Collapsed == nil || !dto.Global.Collapsed.Sidebar {
		t.Errorf("GetConfig after a restart: sync %q, plan %v, collapsed %+v; want off, on, the rail folded",
			dto.Global.PeriodicSync, dto.Global.ShowPullPlan, dto.Global.Collapsed)
	}
}

// A remote window stores its session values in its own entry and leaves
// global.local and the general values alone (#385).
func TestRemoteWindowSessionPrefs(t *testing.T) {
	backendPath := seedConfig(t, "backend.json", nil)
	localPath := seedConfig(t, "local.json", func(c *config.Config) {
		c.Global.ShowPullPlan = new(false)
		c.Global.Local = &config.SessionPrefs{PeriodicSync: "5m"}
		c.Global.Remotes = []config.RemoteEntry{{Alias: "other"}, {Alias: "my-server"}}
	})
	a := newPrefsApp(fileBackend(t, backendPath), localPath)
	a.remote = newRemoteSession(a, "my-server")

	if got := a.GetPeriodicSync(); got != config.DefaultPeriodicSync {
		t.Errorf("GetPeriodicSync of a remote without a value = %q, want the default %s", got, config.DefaultPeriodicSync)
	}
	if err := a.SetPeriodicSync("30m"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetShowPullPlan("auto"); err != nil {
		t.Fatal(err)
	}
	g := loadConfig(t, localPath).Global
	if r := g.Remotes[1]; r.PeriodicSync != "30m" || r.ShowPullPlan != "auto" {
		t.Errorf("remotes[1] = %+v, want 30m and auto", r)
	}
	if r := g.Remotes[0]; r.PeriodicSync != "" || r.ShowPullPlan != "" {
		t.Errorf("another remote's entry changed: %+v", r)
	}
	if g.Local == nil || g.Local.PeriodicSync != "5m" || g.Local.ShowPullPlan != "" || g.PeriodicSync != "" || g.ShowPullPlan == nil || *g.ShowPullPlan {
		t.Errorf("local %+v, general sync %q, plan %v: want them unchanged", g.Local, g.PeriodicSync, g.ShowPullPlan)
	}
	// "auto" is the session's own choice: it reaches the window as unset,
	// which reads as off (#473).
	dto, err := a.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if dto.Global.ShowPullPlan != nil || dto.Global.PeriodicSync != "30m" {
		t.Errorf("GetConfig: plan %v, sync %q; want auto (nil) and 30m", dto.Global.ShowPullPlan, dto.Global.PeriodicSync)
	}
}
