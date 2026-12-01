package config

import (
	"slices"
	"testing"
)

func newTestConfig() *Config {
	return &Config{
		Version: CurrentVersion,
		Global:  GlobalConfig{Roots: []string{"~/00.git"}},
		Accounts: map[string]Account{
			"github-test": {
				Provider: "github", URL: "https://github.com",
				Username: "testuser", Name: "Test", Email: "test@test.com",
				DefaultCredentialType: "gcm",
			},
			"forgejo-test": {
				Provider: "forgejo", URL: "https://forge.home.lan",
				Username: "testuser", Name: "Test", Email: "test@home.lan",
				DefaultCredentialType: "token",
			},
		},
		Sources: map[string]Source{
			"github-test": {
				Account: "github-test",
				Repos: map[string]Repo{
					"testuser/repo-a": {},
				},
			},
		},
	}
}

// --- Account CRUD tests ---

func TestAddAccount(t *testing.T) {
	cfg := newTestConfig()
	acct := Account{Provider: "gitlab", URL: "https://gitlab.com", Username: "u", Name: "N", Email: "e@e"}

	if err := cfg.AddAccount("gitlab-new", acct); err != nil {
		t.Fatalf("AddAccount: %v", err)
	}
	if len(cfg.Accounts) != 3 {
		t.Errorf("accounts = %d, want 3", len(cfg.Accounts))
	}
}

func TestAddAccountDuplicate(t *testing.T) {
	cfg := newTestConfig()
	acct := Account{Provider: "github", URL: "https://github.com", Username: "u", Name: "N", Email: "e@e"}

	if err := cfg.AddAccount("github-test", acct); err == nil {
		t.Error("expected error for duplicate key")
	}
}

func TestAddAccountValidation(t *testing.T) {
	cfg := newTestConfig()

	if err := cfg.AddAccount("", Account{}); err == nil {
		t.Error("expected error for empty key")
	}
	if err := cfg.AddAccount("x", Account{}); err == nil {
		t.Error("expected error for missing fields")
	}
}

func TestUpdateAccount(t *testing.T) {
	cfg := newTestConfig()
	acct := cfg.Accounts["github-test"]
	acct.Name = "Updated Name"

	if err := cfg.UpdateAccount("github-test", acct); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	if cfg.Accounts["github-test"].Name != "Updated Name" {
		t.Error("name not updated")
	}
}

func TestUpdateAccountNotFound(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.UpdateAccount("nonexistent", Account{}); err == nil {
		t.Error("expected error for nonexistent account")
	}
}

func TestDeleteAccount(t *testing.T) {
	cfg := newTestConfig()

	// Should fail — source references it.
	if err := cfg.DeleteAccount("github-test"); err == nil {
		t.Error("expected error: account referenced by source")
	}

	// Delete source first, then account.
	cfg.DeleteSource("github-test")
	if err := cfg.DeleteAccount("github-test"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if len(cfg.Accounts) != 1 {
		t.Errorf("accounts = %d, want 1", len(cfg.Accounts))
	}
}

func TestDeleteAccountNotFound(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.DeleteAccount("nope"); err == nil {
		t.Error("expected error")
	}
}

func TestGetAccountByKey(t *testing.T) {
	cfg := newTestConfig()

	acct, ok := cfg.GetAccountByKey("github-test")
	if !ok {
		t.Fatal("expected to find account")
	}
	if acct.Username != "testuser" {
		t.Errorf("username = %q", acct.Username)
	}

	_, ok = cfg.GetAccountByKey("nope")
	if ok {
		t.Error("expected not found")
	}
}

// --- Source CRUD tests ---

func TestAddSource(t *testing.T) {
	cfg := newTestConfig()
	src := Source{Account: "github-test"}

	if err := cfg.AddSource("new-source", src); err != nil {
		t.Fatalf("AddSource: %v", err)
	}
	if len(cfg.Sources) != 2 {
		t.Errorf("sources = %d, want 2", len(cfg.Sources))
	}
	// Repos should be initialized.
	if cfg.Sources["new-source"].Repos == nil {
		t.Error("repos should be initialized")
	}
}

func TestAddSourceDuplicate(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.AddSource("github-test", Source{Account: "github-test"}); err == nil {
		t.Error("expected error for duplicate")
	}
}

func TestAddSourceBadAccount(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.AddSource("bad", Source{Account: "nonexistent"}); err == nil {
		t.Error("expected error for bad account ref")
	}
}

func TestDeleteSource(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.DeleteSource("github-test"); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if len(cfg.Sources) != 0 {
		t.Errorf("sources = %d, want 0", len(cfg.Sources))
	}
}

// TestSourceOrderFollowsSourceCRUD: a loaded config carries SourceOrder,
// and OrderedSourceKeys returns it as is. Each source change keeps it in
// step with Sources, without writing through a slice a copy shares.
func TestSourceOrderFollowsSourceCRUD(t *testing.T) {
	cfg := newTestConfig()
	cfg.Sources["forgejo-test"] = Source{Account: "forgejo-test"}
	cfg.SourceOrder = []string{"github-test", "forgejo-test"}
	shared := cfg.SourceOrder

	steps := []struct {
		name string
		run  func() error
		want []string
	}{
		{"rename keeps the place", func() error { return cfg.RenameSource("github-test", "renamed") }, []string{"renamed", "forgejo-test"}},
		{"add appends", func() error { return cfg.AddSource("added", Source{Account: "github-test"}) }, []string{"renamed", "forgejo-test", "added"}},
		{"delete drops the key", func() error { return cfg.DeleteSource("forgejo-test") }, []string{"renamed", "added"}},
		{"cascade delete drops every source of the account", func() error {
			_, err := cfg.CascadeDeleteAccount("github-test")
			return err
		}, nil},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got := cfg.OrderedSourceKeys(); !slices.Equal(got, s.want) && (len(got) != 0 || len(s.want) != 0) {
			t.Fatalf("%s: OrderedSourceKeys = %v, want %v", s.name, got, s.want)
		}
	}
	if !slices.Equal(shared, []string{"github-test", "forgejo-test"}) {
		t.Errorf("a copy's SourceOrder changed: %v", shared)
	}
}

// --- Repo CRUD tests ---

func TestAddRepo(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.AddRepo("github-test", "testuser/repo-b", Repo{}); err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	repos, _ := cfg.ListRepos("github-test")
	if len(repos) != 2 {
		t.Errorf("repos = %d, want 2", len(repos))
	}
}

func TestAddRepoDuplicate(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.AddRepo("github-test", "testuser/repo-a", Repo{}); err == nil {
		t.Error("expected error for duplicate repo")
	}
}

func TestAddRepoBadSource(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.AddRepo("nonexistent", "org/repo", Repo{}); err == nil {
		t.Error("expected error for bad source")
	}
}

func TestUpdateRepo(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.UpdateRepo("github-test", "testuser/repo-a", Repo{CredentialType: "ssh"}); err != nil {
		t.Fatalf("UpdateRepo: %v", err)
	}
	repos, _ := cfg.ListRepos("github-test")
	if repos["testuser/repo-a"].CredentialType != "ssh" {
		t.Error("credential_type not updated")
	}
}

func TestUpdateRepoNotFound(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.UpdateRepo("github-test", "nope/nope", Repo{}); err == nil {
		t.Error("expected error")
	}
}

func TestDeleteRepo(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.DeleteRepo("github-test", "testuser/repo-a"); err != nil {
		t.Fatalf("DeleteRepo: %v", err)
	}
	repos, _ := cfg.ListRepos("github-test")
	if len(repos) != 0 {
		t.Errorf("repos = %d, want 0", len(repos))
	}
}

func TestDeleteRepoNotFound(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.DeleteRepo("github-test", "nope"); err == nil {
		t.Error("expected error")
	}
}

func TestListReposBadSource(t *testing.T) {
	cfg := newTestConfig()
	if _, err := cfg.ListRepos("nope"); err == nil {
		t.Error("expected error")
	}
}

func TestCascadeDeleteAccount_SourcesOnly(t *testing.T) {
	cfg := newTestConfig()
	r, err := cfg.CascadeDeleteAccount("github-test")
	if err != nil {
		t.Fatalf("CascadeDeleteAccount: %v", err)
	}
	if len(r.Sources) != 1 || r.Sources[0] != "github-test" {
		t.Errorf("sources = %v, want [github-test]", r.Sources)
	}
	if r.RepoCount != 1 {
		t.Errorf("repoCount = %d, want 1", r.RepoCount)
	}
	if _, ok := cfg.Accounts["github-test"]; ok {
		t.Error("account still present after cascade delete")
	}
	if _, ok := cfg.Sources["github-test"]; ok {
		t.Error("source still present after cascade delete")
	}
}

func TestCascadeDeleteAccount_NotFound(t *testing.T) {
	cfg := newTestConfig()
	if _, err := cfg.CascadeDeleteAccount("nope"); err == nil {
		t.Error("expected error for unknown account")
	}
}

func TestAccountDeletionImpact(t *testing.T) {
	cfg := newTestConfig()
	if err := cfg.AddAccount("gitea-extra", Account{
		Provider: "gitea", URL: "https://gitea.example.com",
		Username: "u", Name: "N", Email: "e@e",
	}); err != nil {
		t.Fatalf("AddAccount: %v", err)
	}
	r := cfg.AccountDeletionImpact("github-test")
	if len(r.Sources) != 1 || r.Sources[0] != "github-test" {
		t.Errorf("sources = %v", r.Sources)
	}
	if r.RepoCount != 1 {
		t.Errorf("repoCount = %d, want 1", r.RepoCount)
	}
	// Impact must not mutate.
	if _, ok := cfg.Accounts["github-test"]; !ok {
		t.Error("impact mutated accounts map")
	}
	if _, ok := cfg.Sources["github-test"]; !ok {
		t.Error("impact mutated sources map")
	}
}

// Renaming the account the GUI shows keeps the GUI on that account.
func TestRenameAccountUpdatesView(t *testing.T) {
	cfg := newTestConfig()
	cfg.Global.Collapsed = &CollapsedState{View: "account:github-test"}
	if err := cfg.RenameAccount("github-test", "github-new"); err != nil {
		t.Fatalf("RenameAccount: %v", err)
	}
	if got := cfg.Global.Collapsed.View; got != "account:github-new" {
		t.Errorf("view = %q, want account:github-new", got)
	}

	// Another account's view stays put.
	cfg.Global.Collapsed.View = "account:forgejo-test"
	if err := cfg.RenameAccount("github-new", "github-other"); err != nil {
		t.Fatalf("RenameAccount: %v", err)
	}
	if got := cfg.Global.Collapsed.View; got != "account:forgejo-test" {
		t.Errorf("view = %q, want account:forgejo-test", got)
	}
}
