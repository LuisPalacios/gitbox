package diag

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/provider"
)

func TestCollect_AllowlistsConfigurationAndActivity(t *testing.T) {
	now := time.Now()
	const (
		token = "ghp_CANARY012345678901234567890123456789"
		path  = "/private/diagnostics-canary/checkout"
		email = "canary-user@some-organisation.example"
		host  = "sensitive-subdomain.example"
	)
	remoteURL := "https://canary-user:" + token + "@" + host + "/organisation/repo"
	cfg := &config.Config{
		Global: config.GlobalConfig{Roots: []string{path}},
		Accounts: map[string]config.Account{
			token: {Provider: "github", URL: remoteURL, Username: "canary-user", Email: email, DefaultCredentialType: "gcm"},
			email: {Provider: host, DefaultCredentialType: token},
		},
		Sources: map[string]config.Source{
			host: {Folder: path, Account: token, Repos: map[string]config.Repo{
				remoteURL: {CredentialType: "ssh"},
				email:     {CredentialType: path},
			}},
		},
	}
	activity := &Activity{}
	depth := 3
	raw := strings.Join([]string{token, path, email, host}, " ")
	activity.Record(Fetch, now.Add(-time.Second), now, &depth, path, &git.GitError{
		Code: git.CodeAuthFailed, Op: raw, Host: host, Detail: raw, Hint: raw, Err: errors.New(raw),
	})
	depth = 4
	activity.Record(RepoProbe, now, now, nil, path, &provider.ProviderError{Class: provider.ClassRateLimited, Detail: raw})
	activity.Record(RepoProbe, now, now, nil, path, &provider.ProviderError{Class: provider.ProviderClass(host), Detail: raw})
	activity.Record(FetchAll, now, now, nil, "", &git.GitError{Code: git.CodeCancelled})
	activity.Record(OperationCode(host), now, now, nil, path, errors.New(raw))
	state := State{
		AppVersion: "v2.7.4-62-g09d8821-dev",
		Commit:     "09d8821d2e7ca13a07c552577978864a3ac88a24",
		GitVersion: "git version 2.50.1 (Apple Git-155.1)\n",
		Config:     cfg,
		Activity:   activity,
		Scheduler:  []Task{{Name: "fetch-all", InFlight: true, LastResult: raw}, {Name: host, LastResult: "ok"}},
		StartupMS:  map[string]int64{"firstRow": 7, token: 90},
	}
	b := Collect(state, now)
	doc, err := b.Document()
	if err != nil {
		t.Fatal(err)
	}
	for _, canary := range []string{token, path, email, host, "canary-user", "organisation/repo"} {
		if strings.Contains(doc, canary) {
			t.Errorf("bundle contains a canary %q", canary)
		}
	}
	if b.SchemaVersion != 2 || b.AppVersion != state.AppVersion || b.Commit != state.Commit || b.GitVersion != "2.50.1" {
		t.Fatalf("missing build identity: %+v", b)
	}
	c := b.Config
	providers := map[string]int{}
	for _, a := range c.Accounts {
		providers[a.Provider]++
	}
	if providers["github"] != 1 || providers["other"] != 1 || len(c.Clones) != 2 || len(c.Roots) != 1 || len(c.Sources) != 1 {
		t.Fatalf("wrong projected structure: %+v", c)
	}
	credentials := map[string]int{}
	for _, a := range c.Accounts {
		credentials[a.CredentialType]++
	}
	for _, r := range c.Clones {
		credentials[r.CredentialType]++
	}
	if credentials["gcm"] != 1 || credentials["ssh"] != 1 || credentials["other"] != 2 {
		t.Fatalf("wrong credential types: %+v", credentials)
	}
	// A failure on a path no clone row names keeps no repository id: the
	// bundle carries no digest of a path.
	wantID := ""
	if len(b.Operations) != 4 {
		t.Fatalf("wrong operations: %+v", b.Operations)
	}
	fetch, probe, other := b.Operations[0], b.Operations[1], b.Operations[2]
	if fetch.RepoID != wantID || fetch.ErrorCode != "git.auth_failed" || !fetch.Failed ||
		fetch.DurationMS != 1000 || fetch.QueueDepth == nil || *fetch.QueueDepth != 3 {
		t.Fatalf("wrong fetch: %+v", fetch)
	}
	if probe.RepoID != wantID || probe.ErrorCode != "provider.rate_limited" || other.ErrorCode != "provider.unknown" {
		t.Fatalf("wrong provider errors: %+v and %+v", probe, other)
	}
	bulk := b.Operations[3]
	if !bulk.Failed || bulk.ErrorCode != "git.cancelled" || bulk.RepoID != "" {
		t.Fatalf("wrong fleet error without a path: %+v", bulk)
	}
	if len(b.Scheduler) != 1 || b.Scheduler[0].LastResult != "" || !b.Scheduler[0].InFlight ||
		len(b.StartupMS) != 1 || b.StartupMS["firstRow"] != 7 {
		t.Fatalf("wrong scheduler or startup snapshot: %+v %+v", b.Scheduler, b.StartupMS)
	}
}

func TestCollect_RecognizesBuildVersions(t *testing.T) {
	for _, tc := range []struct{ app, git, wantApp, wantGit string }{
		{"v2.7.4", "git version 2.44.0.windows.1\r\n", "v2.7.4", "2.44.0.windows.1"},
		{"v2.7.4-62-g09d8821-gate", "git version 2.39.5", "v2.7.4-62-g09d8821-gate", "2.39.5"},
		{"v2.7.4-rc.1", "git version 2.48.0\n", "v2.7.4-rc.1", "2.48.0"},
		{"09d8821-dirty-dev", "git version 2.50.1 (Apple Git-155)", "09d8821-dirty-dev", "2.50.1"},
		{"internal.example", "git version 2.1.2\n/home/canary", "unknown", "unknown"},
	} {
		b := Collect(State{AppVersion: tc.app, GitVersion: tc.git}, time.Now())
		if b.AppVersion != tc.wantApp || b.GitVersion != tc.wantGit {
			t.Errorf("got %s / %s, want %s / %s", b.AppVersion, b.GitVersion, tc.wantApp, tc.wantGit)
		}
	}
}

func TestActivity_CapsAndExpiresSamples(t *testing.T) {
	now := time.Now()
	var a Activity
	a.Record(Clone, now, now, nil, "", nil)
	a.Record(Status, now.Add(-activityWindow-time.Second), now.Add(-activityWindow-time.Second), nil, "", nil)
	if records := a.recent(now); len(records) != 1 || records[0].Code != Clone {
		t.Fatalf("expired sample survived: %+v", records)
	}
	for i := range maxOperations + 3 {
		a.Record(Fetch, now.Add(-time.Millisecond*time.Duration(i)), now, &i, "", nil)
	}
	records := a.recent(now)
	if len(records) != maxOperations || *records[0].QueueDepth != 3 ||
		*records[len(records)-1].QueueDepth != maxOperations+2 {
		t.Fatalf("ring did not keep the most recent records")
	}
	*records[0].QueueDepth = 42
	if *a.recent(now)[0].QueueDepth != 3 {
		t.Fatal("snapshot changed the retained activity")
	}
}

func TestRedact_RefusesRecognizablePrivateText(t *testing.T) {
	for _, raw := range []string{
		`{"unknown":"/home/canary"}`, `{"unknown":"C:\\Users\\canary"}`, `{"unknown":"https://canary.example"}`,
		`{"unknown":"canary@example.test"}`, `{"unknown":"ghp_CANARY0123456789"}`,
	} {
		if document, err := Redact(raw); document != "" || err == nil {
			t.Errorf("accepted unsafe text: %s", document)
		}
	}
}

// TestCollect_AnonymisesConfigurationStructure seeds every identifying field
// of a configuration with a plain-word canary, which Redact's pattern check
// would not catch, and checks that the structure (#475) carries none of
// them while its placeholders, choices, flags and statuses survive.
func TestCollect_AnonymisesConfigurationStructure(t *testing.T) {
	now := time.Now()
	canaries := map[string]string{
		"accountKey": "quokkaAccount", "otherAccountKey": "wombatAccount", "host": "quokkahost",
		"username": "quokkauser", "name": "Quokkaperson", "email": "quokkamail",
		"sshHost": "quokkasshalias", "sshHostname": "quokkasshhost", "transition": "quokkarename",
		"sourceKey": "quokkaSource", "folder": "quokkafolder", "sourceRoot": "quokkasourceroot",
		"repoKey": "quokkaorg/quokkarepo", "repoName": "Quokkaauthorname", "repoEmail": "quokkaauthor",
		"idFolder": "quokkaidfolder", "cloneFolder": "quokkaclonefolder", "repoRoot": "quokkareporoot",
		"workspace": "quokkaworkspace", "root": "quokkaroot", "secondRoot": "wombatroot",
		"ignored": "quokkaignored", "collapsed": "quokkacollapsed", "remoteAlias": "quokkaremote",
		"remoteDir": "quokkaserverdir", "remoteEditor": "quokkaeditor", "editorName": "quokkaide",
		"editorCommand": "quokkaidecmd", "harness": "quokkaharness", "terminal": "quokkaterm",
		"shell": "quokkashell", "profile": "quokkaprofile", "sshFolder": "quokkasshfolder",
		"gcmHelper": "quokkahelper", "mirrorKey": "quokkaMirror", "mirrorRepo": "quokkamirrorrepo",
		"mirrorTarget": "quokkatarget", "mirrorError": "quokkamirrorfailure", "clonePath": "quokkaclonepath",
		"statusText": "quokkastatustext", "credentialText": "quokkacredentialtext",
		"remoteVersion": "quokkaversion",
	}
	c := canaries
	cfg := &config.Config{
		Version: 5,
		Global: config.GlobalConfig{
			Roots:         []string{c["root"], c["secondRoot"]},
			IgnoredClones: []string{c["ignored"]},
			Language:      "es", Theme: "dark", PeriodicSync: "15m", SessionView: "pill", RemoteTint: "#14b8a6",
			ShowPullPlan:     new(true),
			Collapsed:        &config.CollapsedState{Sources: []string{c["collapsed"]}},
			CredentialSSH:    &config.SSHGlobal{SSHFolder: c["sshFolder"]},
			CredentialGCM:    &config.GCMGlobal{Helper: c["gcmHelper"], CredentialStore: "keychain"},
			Editors:          []config.EditorEntry{{Name: c["editorName"], Command: c["editorCommand"]}},
			AIHarnesses:      []config.AIHarnessEntry{{Name: c["harness"], Command: c["harness"], Missing: true}},
			TerminalApps:     []config.TerminalApp{{ID: c["terminal"], Name: c["terminal"], Command: c["terminal"]}},
			Shells:           []config.ShellEntry{{ID: c["shell"], Name: c["shell"], Command: c["shell"]}},
			TerminalProfiles: []config.TerminalProfile{{ID: c["profile"], Name: c["profile"], TerminalID: c["terminal"], ShellID: c["shell"]}},
			Local:            &config.SessionPrefs{MaxFetchAge: "6h", IdleSweep: "off"},
			Remotes: []config.RemoteEntry{{Alias: c["remoteAlias"], ServerDir: c["remoteDir"], Editor: c["remoteEditor"],
				ServerOS: "linux", ServerArch: "arm64", ServerVersion: c["remoteVersion"], PeriodicSync: "30m"}},
		},
		Accounts: map[string]config.Account{
			c["accountKey"]: {Provider: "gitea", URL: "https://" + c["host"] + ":3000", Username: c["username"],
				Name: c["name"], Email: c["email"], DefaultCredentialType: "ssh",
				SSH:                  &config.SSHConfig{Host: c["sshHost"], Hostname: c["sshHostname"], KeyType: "ed25519"},
				CredentialTransition: &config.CredentialTransition{RenameTo: c["transition"]}},
			c["otherAccountKey"]: {Provider: "github", URL: "https://" + c["host"], Username: c["username"],
				DefaultCredentialType: "gcm", GCM: &config.GCMConfig{Provider: "github", UseHTTPPath: true}},
		},
		Sources: map[string]config.Source{
			c["sourceKey"]: {Account: c["accountKey"], Folder: c["folder"], Root: c["sourceRoot"], Repos: map[string]config.Repo{
				c["repoKey"]: {Name: c["repoName"], Email: c["repoEmail"], IdFolder: c["idFolder"],
					CloneFolder: "~/" + c["cloneFolder"], Root: c["secondRoot"], Container: true, Workspace: c["workspace"],
					FetchAllRemotes: true, CredentialType: "token"},
			}},
		},
		Mirrors: map[string]config.Mirror{
			c["mirrorKey"]: {AccountSrc: c["accountKey"], AccountDst: c["otherAccountKey"], Repos: map[string]config.MirrorRepo{
				c["mirrorRepo"]: {Direction: "push", Origin: "src", TargetRepo: c["mirrorTarget"], Error: c["mirrorError"]},
			}},
		},
	}
	activity := &Activity{}
	activity.Record(Fetch, now, now, nil, c["clonePath"], &git.GitError{Code: git.CodeOffline, Detail: c["statusText"]})
	state := State{
		Config: cfg,
		Clones: []CloneState{{Source: c["sourceKey"], Repo: c["repoKey"], Path: c["clonePath"], State: "behind", Behind: 3, UpstreamGone: true},
			{Source: c["sourceKey"], Repo: "missing", State: c["statusText"]}},
		Credentials: map[string]string{c["accountKey"]: "ok", c["otherAccountKey"]: c["credentialText"]},
		Activity:    activity,
	}
	b := Collect(state, now)
	doc, err := b.Document()
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(doc)
	for field, canary := range canaries {
		for _, part := range strings.FieldsFunc(canary, func(r rune) bool { return r == '/' }) {
			if strings.Contains(lower, strings.ToLower(part)) {
				t.Errorf("the bundle carries the %s canary %q", field, part)
			}
		}
	}

	s := b.Config
	// Accounts sort by key: quokkaAccount before wombatAccount.
	if len(s.Accounts) != 2 || len(s.Hosts) != 1 || s.Hosts[0].Accounts != 2 {
		t.Fatalf("wrong accounts or hosts: %+v %+v", s.Accounts, s.Hosts)
	}
	gitea, github := s.Accounts[0], s.Accounts[1]
	if gitea != (AccountInfo{ID: "account-1", Provider: "gitea", Host: "host-1", CredentialType: "ssh", SSHKeyType: "ed25519",
		HasIdentity: true, CredentialTransition: true, Status: "ok"}) {
		t.Errorf("wrong first account: %+v", gitea)
	}
	if github != (AccountInfo{ID: "account-2", Provider: "github", Host: "host-1", CredentialType: "gcm", GCMProvider: "github",
		GCMUseHTTPPath: true, Status: "other"}) {
		t.Errorf("wrong second account: %+v", github)
	}
	if len(s.Sources) != 1 || s.Sources[0] != (SourceInfo{ID: "source-1", Account: "account-1", Root: "unlisted", CustomFolder: true, Clones: 1}) {
		t.Errorf("wrong sources: %+v", s.Sources)
	}
	want := CloneInfo{ID: "repo-1", Source: "source-1", Account: "account-1", Root: "root-2", CredentialType: "token",
		Flags:  CloneFlags{FetchAllRemotes: true, Container: true, HasWorkspace: true, CustomFolder: true, AbsoluteFolder: true, IdentityOverride: true},
		Status: CloneStatus{State: "behind", Behind: 3, UpstreamGone: true}}
	if len(s.Clones) != 1 || s.Clones[0] != want {
		t.Errorf("wrong clones: %+v", s.Clones)
	}
	if len(s.Roots) != 2 || s.Roots[0] != (RootInfo{ID: "root-1", Default: true}) || s.Roots[1] != (RootInfo{ID: "root-2", Clones: 1}) {
		t.Errorf("wrong roots: %+v", s.Roots)
	}
	if len(s.Mirrors) != 1 || s.Mirrors[0] != (MirrorInfo{ID: "mirror-1", Source: "account-1", Target: "account-2", Repos: 1, Push: 1, Errors: 1}) {
		t.Errorf("wrong mirrors: %+v", s.Mirrors)
	}
	if len(b.Operations) != 1 || b.Operations[0].RepoID != "repo-1" || b.Operations[0].ErrorCode != "git.offline" {
		t.Errorf("the failure does not name its clone's placeholder: %+v", b.Operations)
	}
	g := s.Global
	if g.Language != "es" || g.Theme != "dark" || g.PeriodicSync != "15m" || g.SessionView != "pill" || g.RemoteTint != "#14b8a6" ||
		g.ShowPullPlan == nil || !*g.ShowPullPlan || g.Local == nil || g.Local.MaxFetchAge != "6h" || g.Local.IdleSweep != "off" ||
		!g.CredentialSSH || !g.SSHFolderSet || !g.GCMHelperSet || g.GCMCredentialStore != "keychain" {
		t.Errorf("global settings lost their values: %+v", g)
	}
	if g.Counts != (GlobalCounts{Roots: 2, IgnoredClones: 1, Collapsed: 1, Editors: 1, AIHarnesses: 1, AIHarnessesMissing: 1,
		TerminalApps: 1, Shells: 1, TerminalProfiles: 1}) {
		t.Errorf("wrong global counts: %+v", g.Counts)
	}
	if len(g.Remotes) != 1 || g.Remotes[0].ID != "remote-1" || g.Remotes[0].ServerOS != "linux" || g.Remotes[0].ServerArch != "arm64" ||
		g.Remotes[0].ServerVersion != "other" || g.Remotes[0].Prefs == nil || g.Remotes[0].Prefs.PeriodicSync != "30m" {
		t.Errorf("wrong remotes: %+v", g.Remotes)
	}
}
