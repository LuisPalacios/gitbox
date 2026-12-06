//go:build !gitboxserver

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/diag"
	"github.com/LuisPalacios/gitbox/pkg/git"
	"github.com/LuisPalacios/gitbox/pkg/git/testutil"
	wailsrt "github.com/wailsapp/wails/v2/pkg/runtime"
)

func TestExportDiagnostics_SavesOnlyReviewedBytes(t *testing.T) {
	git.SetRunnerForTest(t, testutil.RunnerFunc(func(_ context.Context, req git.Request) (git.Result, error) {
		if !reflect.DeepEqual(req.Args, []string{"--version"}) {
			t.Fatalf("unexpected Git operation: %v", req.Args)
		}
		return git.Result{Stdout: []byte("git version 2.50.1\n")}, nil
	}))
	dir := t.TempDir()
	a := NewApp()
	t.Cleanup(a.stopRefresh)
	a.cfgPath = filepath.Join(dir, "gitbox.json")
	const configContents = "do not replace the active configuration"
	if err := os.WriteFile(a.cfgPath, []byte(configContents), 0o600); err != nil {
		t.Fatal(err)
	}
	a.cfg = &config.Config{Global: config.GlobalConfig{Roots: []string{dir}}}
	a.timing.mark("decode")

	path := filepath.Join(dir, "report.json")
	selected := path
	var dialogs int
	original := saveDiagnosticsFile
	t.Cleanup(func() { saveDiagnosticsFile = original })
	saveDiagnosticsFile = func(_ context.Context, options wailsrt.SaveDialogOptions) (string, error) {
		dialogs++
		if options.DefaultFilename != "gitbox-diagnostics.json" {
			t.Fatalf("unexpected save dialog: %+v", options)
		}
		return selected, nil
	}
	if saved, err := a.ExportDiagnostics("{}"); saved || err == nil || dialogs != 0 {
		t.Fatalf("export without preview: saved=%v err=%v dialogs=%d", saved, err, dialogs)
	}

	doc, err := a.PreviewDiagnostics()
	if err != nil {
		t.Fatal(err)
	}
	var b diag.Bundle
	if err := json.Unmarshal([]byte(doc), &b); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.StartupMS["decode"]; !ok || b.GitVersion != "2.50.1" || len(b.Config.Roots) != 1 || strings.Contains(doc, dir) {
		t.Fatalf("wrong projection: %+v", b)
	}
	if saved, err := a.ExportDiagnostics(doc + " "); saved || err == nil || dialogs != 0 {
		t.Fatalf("export accepted altered JSON: saved=%v err=%v dialogs=%d", saved, err, dialogs)
	}

	a.diagnostics.Record(diag.Fetch, time.Now(), time.Now(), nil, dir, &git.GitError{Code: git.CodeOffline})
	a.cfg.Global.Roots = append(a.cfg.Global.Roots, filepath.Join(dir, "another"))
	selected = ""
	if saved, err := a.ExportDiagnostics(doc); saved || err != nil {
		t.Fatalf("cancel: saved=%v err=%v", saved, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cancel left a file: %v", err)
	}
	selected = a.cfgPath
	if saved, err := a.ExportDiagnostics(doc); saved || err == nil {
		t.Fatalf("active config overwrite: saved=%v err=%v", saved, err)
	}
	if data, err := os.ReadFile(a.cfgPath); err != nil || string(data) != configContents {
		t.Fatalf("active config changed: %v", err)
	}
	selected = path
	if saved, err := a.ExportDiagnostics(doc); !saved || err != nil {
		t.Fatalf("export: saved=%v err=%v", saved, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != doc {
		t.Fatalf("file differs from the reviewed bytes: %v", err)
	}
}

func TestDiagnostics_RemoteWindowRefusesPreviewAndExport(t *testing.T) {
	a := NewApp()
	a.backend = &RemoteBackend{}
	if doc, err := a.PreviewDiagnostics(); doc != "" || err == nil {
		t.Fatalf("remote preview: document=%q err=%v", doc, err)
	}
	if saved, err := a.ExportDiagnostics("{}"); saved || err == nil {
		t.Fatalf("remote export: saved=%v err=%v", saved, err)
	}
}

// The bundle reports each account's last credential check and each clone's
// last status as allowlisted enums (#475): never the check's message, and
// never a status that no longer matches the account's credentials.
func TestDiagnostics_ReportsLastStatusAsEnums(t *testing.T) {
	git.SetRunnerForTest(t, testutil.RunnerFunc(func(context.Context, git.Request) (git.Result, error) {
		return git.Result{Stdout: []byte("git version 2.50.1\n")}, nil
	}))
	a, _ := refreshTestApp(t, 2)
	defer a.stopRefresh()
	const canary = "quokkaCredentialMessage"
	a.refreshHooks.credential = func(context.Context, config.Account, string, *config.Config) credential.StatusResult {
		return credential.StatusResult{Primary: credential.StatusWarning, PAT: credential.StatusNone, Overall: credential.StatusWarning, PrimaryDetail: canary}
	}
	if got := a.CredentialVerify("account-a"); got.Status != "warning" {
		t.Fatalf("CredentialVerify() = %q, want warning", got.Status)
	}
	// An absolute path: a relative one resolves against cmd/gui, and on a
	// case-sensitive disk the path key then lists that folder, which ties
	// the package's cached test result to the folders a build regenerates
	// (#592).
	canaryPath := filepath.Join(t.TempDir(), canary)
	a.refreshMu.Lock()
	for _, source := range a.cfg.OrderedSourceKeys() {
		src := a.cfg.Sources[source]
		for _, repo := range src.OrderedRepoKeys() {
			a.cachedStatus = append(a.cachedStatus, StatusResult{Source: source, Repo: repo, Path: canaryPath, State: "behind", Behind: 2, Error: canary})
		}
	}
	a.refreshMu.Unlock()

	bundle := func() (diag.Bundle, string) {
		doc, err := a.PreviewDiagnostics()
		if err != nil {
			t.Fatal(err)
		}
		var b diag.Bundle
		if err := json.Unmarshal([]byte(doc), &b); err != nil {
			t.Fatal(err)
		}
		return b, doc
	}
	b, doc := bundle()
	if strings.Contains(doc, canary) {
		t.Fatal("the bundle carries the check's message or the clone's path")
	}
	statuses := map[string]int{}
	for _, acct := range b.Config.Accounts {
		statuses[acct.Status]++
	}
	if statuses["warning"] != 1 || len(b.Config.Accounts)-statuses["warning"] != statuses["unknown"] {
		t.Fatalf("account statuses = %v, want account-a's warning and unknown for the rest", statuses)
	}
	if len(b.Config.Clones) == 0 || b.Config.Clones[0].Status.State != "behind" || b.Config.Clones[0].Status.Behind != 2 {
		t.Fatalf("clone status = %+v, want behind by 2", b.Config.Clones)
	}

	a.invalidateCredential("account-a")
	b, _ = bundle()
	for _, acct := range b.Config.Accounts {
		if acct.Status != "unknown" {
			t.Fatalf("a changed credential keeps its old status: %+v", acct)
		}
	}
}
