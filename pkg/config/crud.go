package config

import (
	"fmt"
	"maps"
	"slices"
	"sort"
)

// --- Account CRUD ---

// AddAccount adds a new account. Returns error if key already exists.
func (c *Config) AddAccount(key string, acct Account) error {
	if key == "" {
		return fmt.Errorf("account key cannot be empty")
	}
	if _, exists := c.Accounts[key]; exists {
		return existsError("account %q already exists", key)
	}
	if err := validateAccount(key, acct); err != nil {
		return err
	}
	if c.Accounts == nil {
		c.Accounts = make(map[string]Account)
	}
	c.Accounts[key] = acct
	return nil
}

// UpdateAccount updates an existing account. Returns error if not found.
func (c *Config) UpdateAccount(key string, acct Account) error {
	previous, exists := c.Accounts[key]
	if !exists {
		return notFoundError("account %q not found", key)
	}
	if err := validateAccount(key, acct); err != nil {
		return err
	}
	acct.extra = previous.extra
	c.Accounts[key] = acct
	return nil
}

// DeleteAccount removes an account. Returns error if sources or mirrors still reference it.
// This is the strict contract used by CLI/TUI. GUI callers that want cascade
// semantics should use CascadeDeleteAccount instead.
func (c *Config) DeleteAccount(key string) error {
	if _, exists := c.Accounts[key]; !exists {
		return notFoundError("account %q not found", key)
	}
	for srcName, src := range c.Sources {
		if src.Account == key {
			return fmt.Errorf("cannot delete account %q: referenced by source %q", key, srcName)
		}
	}
	for mirrorName, m := range c.Mirrors {
		if m.AccountSrc == key || m.AccountDst == key {
			return fmt.Errorf("cannot delete account %q: referenced by mirror %q", key, mirrorName)
		}
	}
	delete(c.Accounts, key)
	return nil
}

// AccountDeletionReport describes what CascadeDeleteAccount removed (or what
// AccountDeletionImpact would remove). All slices are sorted for stable
// rendering in the UI.
type AccountDeletionReport struct {
	// Sources keys removed.
	Sources []string
	// Mirrors keys removed.
	Mirrors []string
	// RepoCount is the number of repos in the removed sources. Informational;
	// the clone-on-disk count is computed separately by the GUI.
	RepoCount int
}

// CascadeDeleteAccount removes an account and every source and mirror that
// references it.
//
// Unlike the strict DeleteAccount (used by CLI/TUI), cascade semantics are
// the only safe path for the GUI: leaving a dangling mirror reference behind would trip the on-load validator and, prior to
// issue #60's other fixes, cause total config loss on the next launch.
func (c *Config) CascadeDeleteAccount(key string) (*AccountDeletionReport, error) {
	if _, exists := c.Accounts[key]; !exists {
		return nil, notFoundError("account %q not found", key)
	}

	report := accountDeletionReport(c, key)

	for _, s := range report.Sources {
		delete(c.Sources, s)
	}
	c.SourceOrder = slices.DeleteFunc(slices.Clone(c.SourceOrder), func(k string) bool { return slices.Contains(report.Sources, k) })
	for _, m := range report.Mirrors {
		delete(c.Mirrors, m)
	}
	delete(c.Accounts, key)
	return report, nil
}

// AccountDeletionImpact reports what CascadeDeleteAccount would remove for
// the given key. Read-only — does not mutate the config.
func (c *Config) AccountDeletionImpact(key string) *AccountDeletionReport {
	return accountDeletionReport(c, key)
}

// accountDeletionReport computes the cascade report without mutating the
// config. Returns sorted slices and counts.
func accountDeletionReport(c *Config, key string) *AccountDeletionReport {
	r := &AccountDeletionReport{}

	for srcName, src := range c.Sources {
		if src.Account == key {
			r.Sources = append(r.Sources, srcName)
			r.RepoCount += len(src.Repos)
		}
	}
	for mirrorName, m := range c.Mirrors {
		if m.AccountSrc == key || m.AccountDst == key {
			r.Mirrors = append(r.Mirrors, mirrorName)
		}
	}

	sort.Strings(r.Sources)
	sort.Strings(r.Mirrors)
	return r
}

// RenameAccount moves an account from oldKey to newKey and updates all
// source references. Returns error if oldKey not found or newKey already exists.
func (c *Config) RenameAccount(oldKey, newKey string) error {
	if newKey == "" {
		return fmt.Errorf("new account key cannot be empty")
	}
	if _, exists := c.Accounts[oldKey]; !exists {
		return notFoundError("account %q not found", oldKey)
	}
	if _, exists := c.Accounts[newKey]; exists {
		return existsError("account %q already exists", newKey)
	}
	c.Accounts[newKey] = c.Accounts[oldKey]
	delete(c.Accounts, oldKey)

	// Update all source references.
	for srcKey, src := range c.Sources {
		if src.Account == oldKey {
			src.Account = newKey
			c.Sources[srcKey] = src
		}
	}

	// Update all mirror references.
	for mirrorKey, m := range c.Mirrors {
		changed := false
		if m.AccountSrc == oldKey {
			m.AccountSrc = newKey
			changed = true
		}
		if m.AccountDst == oldKey {
			m.AccountDst = newKey
			changed = true
		}
		if changed {
			c.Mirrors[mirrorKey] = m
		}
	}

	// Keep the GUI on the renamed account's view.
	if cs := c.Global.Collapsed; cs != nil && cs.View == AccountViewPrefix+oldKey {
		cs.View = AccountViewPrefix + newKey
	}
	return nil
}

// GetAccountByKey returns an account by key.
func (c *Config) GetAccountByKey(key string) (Account, bool) {
	acct, ok := c.Accounts[key]
	return acct, ok
}

// ListAccounts returns all accounts.
func (c *Config) ListAccounts() map[string]Account {
	return c.Accounts
}

func validateAccount(key string, acct Account) error {
	if acct.Provider == "" {
		return fmt.Errorf("account %q: provider is required", key)
	}
	if acct.URL == "" {
		return fmt.Errorf("account %q: url is required", key)
	}
	if acct.Username == "" {
		return fmt.Errorf("account %q: username is required", key)
	}
	if acct.Name == "" {
		return fmt.Errorf("account %q: name is required", key)
	}
	if acct.Email == "" {
		return fmt.Errorf("account %q: email is required", key)
	}
	if acct.FetchConcurrency < 0 {
		return fmt.Errorf("account %q: fetch_concurrency cannot be negative", key)
	}
	return nil
}

// --- Source CRUD ---

// AddSource adds a new source. Returns error if key exists or account ref is invalid.
func (c *Config) AddSource(key string, src Source) error {
	if key == "" {
		return fmt.Errorf("source key cannot be empty")
	}
	if _, exists := c.Sources[key]; exists {
		return existsError("source %q already exists", key)
	}
	if src.Account == "" {
		return fmt.Errorf("source %q: account is required", key)
	}
	if _, ok := c.Accounts[src.Account]; !ok {
		return fmt.Errorf("source %q: references unknown account %q", key, src.Account)
	}
	if c.Sources == nil {
		c.Sources = make(map[string]Source)
	}
	if src.Repos == nil {
		src.Repos = make(map[string]Repo)
	}
	c.Sources[key] = src
	// SourceOrder is replaced, never written through: a copy of the config
	// may share its backing array (#173).
	if len(c.SourceOrder) > 0 {
		c.SourceOrder = append(slices.Clip(c.SourceOrder), key)
	}
	return nil
}

// UpdateSource updates an existing source. Returns error if not found.
func (c *Config) UpdateSource(key string, src Source) error {
	previous, exists := c.Sources[key]
	if !exists {
		return notFoundError("source %q not found", key)
	}
	if src.Account == "" {
		return fmt.Errorf("source %q: account is required", key)
	}
	if _, ok := c.Accounts[src.Account]; !ok {
		return fmt.Errorf("source %q: references unknown account %q", key, src.Account)
	}
	src.extra = previous.extra
	cloned := false
	for repoKey, repo := range src.Repos {
		if old, exists := previous.Repos[repoKey]; exists && repo.extra != old.extra {
			if !cloned {
				src.Repos = maps.Clone(src.Repos)
				cloned = true
			}
			repo.extra = old.extra
			src.Repos[repoKey] = repo
		}
	}
	c.Sources[key] = src
	return nil
}

// DeleteSource removes a source and all its repos.
func (c *Config) DeleteSource(key string) error {
	if _, exists := c.Sources[key]; !exists {
		return notFoundError("source %q not found", key)
	}
	delete(c.Sources, key)
	c.SourceOrder = slices.DeleteFunc(slices.Clone(c.SourceOrder), func(k string) bool { return k == key })
	return nil
}

// RenameSource moves a source from oldKey to newKey.
// Returns error if oldKey not found or newKey already exists.
// The source keeps its place in SourceOrder: OrderedSourceKeys, and every
// caller that walks it, sees the new key.
func (c *Config) RenameSource(oldKey, newKey string) error {
	if newKey == "" {
		return fmt.Errorf("new source key cannot be empty")
	}
	if _, exists := c.Sources[oldKey]; !exists {
		return notFoundError("source %q not found", oldKey)
	}
	if _, exists := c.Sources[newKey]; exists {
		return existsError("source %q already exists", newKey)
	}
	c.Sources[newKey] = c.Sources[oldKey]
	delete(c.Sources, oldKey)
	if i := slices.Index(c.SourceOrder, oldKey); i >= 0 {
		order := slices.Clone(c.SourceOrder)
		order[i] = newKey
		c.SourceOrder = order
	}
	return nil
}

// ListSources returns all sources.
func (c *Config) ListSources() map[string]Source {
	return c.Sources
}

// --- Repo CRUD ---

// AddRepo adds a repo to a source. Returns error if source not found or repo exists.
func (c *Config) AddRepo(sourceKey, repoKey string, repo Repo) error {
	src, ok := c.Sources[sourceKey]
	if !ok {
		return notFoundError("source %q not found", sourceKey)
	}
	if repoKey == "" {
		return fmt.Errorf("repo key cannot be empty")
	}
	if _, exists := src.Repos[repoKey]; exists {
		return existsError("repo %q already exists in source %q", repoKey, sourceKey)
	}
	if src.Repos == nil {
		src.Repos = make(map[string]Repo)
	}
	src.Repos[repoKey] = repo
	c.Sources[sourceKey] = src
	return nil
}

// UpdateRepo updates a repo in a source. Returns error if not found.
func (c *Config) UpdateRepo(sourceKey, repoKey string, repo Repo) error {
	src, ok := c.Sources[sourceKey]
	if !ok {
		return notFoundError("source %q not found", sourceKey)
	}
	previous, exists := src.Repos[repoKey]
	if !exists {
		return notFoundError("repo %q not found in source %q", repoKey, sourceKey)
	}
	repo.extra = previous.extra
	src.Repos[repoKey] = repo
	c.Sources[sourceKey] = src
	return nil
}

// DeleteRepo removes a repo from a source.
func (c *Config) DeleteRepo(sourceKey, repoKey string) error {
	src, ok := c.Sources[sourceKey]
	if !ok {
		return notFoundError("source %q not found", sourceKey)
	}
	if _, exists := src.Repos[repoKey]; !exists {
		return notFoundError("repo %q not found in source %q", repoKey, sourceKey)
	}
	delete(src.Repos, repoKey)
	c.Sources[sourceKey] = src
	return nil
}

// ListRepos returns all repos for a source.
func (c *Config) ListRepos(sourceKey string) (map[string]Repo, error) {
	src, ok := c.Sources[sourceKey]
	if !ok {
		return nil, notFoundError("source %q not found", sourceKey)
	}
	return src.Repos, nil
}

// --- Mirror CRUD ---

// AddMirror adds a new mirror group. Returns error if key exists or account refs are invalid.
func (c *Config) AddMirror(key string, m Mirror) error {
	if key == "" {
		return fmt.Errorf("mirror key cannot be empty")
	}
	if _, exists := c.Mirrors[key]; exists {
		return existsError("mirror %q already exists", key)
	}
	if err := c.validateMirror(key, m); err != nil {
		return err
	}
	if c.Mirrors == nil {
		c.Mirrors = make(map[string]Mirror)
	}
	if m.Repos == nil {
		m.Repos = make(map[string]MirrorRepo)
	}
	c.Mirrors[key] = m
	return nil
}

// UpdateMirror updates an existing mirror group. Returns error if not found.
func (c *Config) UpdateMirror(key string, m Mirror) error {
	if _, exists := c.Mirrors[key]; !exists {
		return notFoundError("mirror %q not found", key)
	}
	if err := c.validateMirror(key, m); err != nil {
		return err
	}
	c.Mirrors[key] = m
	return nil
}

// DeleteMirror removes a mirror group and all its repos.
func (c *Config) DeleteMirror(key string) error {
	if _, exists := c.Mirrors[key]; !exists {
		return notFoundError("mirror %q not found", key)
	}
	delete(c.Mirrors, key)
	return nil
}

// RenameMirror moves a mirror from oldKey to newKey.
func (c *Config) RenameMirror(oldKey, newKey string) error {
	if newKey == "" {
		return fmt.Errorf("new mirror key cannot be empty")
	}
	if _, exists := c.Mirrors[oldKey]; !exists {
		return notFoundError("mirror %q not found", oldKey)
	}
	if _, exists := c.Mirrors[newKey]; exists {
		return existsError("mirror %q already exists", newKey)
	}
	c.Mirrors[newKey] = c.Mirrors[oldKey]
	delete(c.Mirrors, oldKey)
	return nil
}

// ListMirrors returns all mirrors.
func (c *Config) ListMirrors() map[string]Mirror {
	return c.Mirrors
}

// AddMirrorRepo adds a repo to a mirror group. Returns error if mirror not found or repo exists.
func (c *Config) AddMirrorRepo(mirrorKey, repoKey string, repo MirrorRepo) error {
	m, ok := c.Mirrors[mirrorKey]
	if !ok {
		return notFoundError("mirror %q not found", mirrorKey)
	}
	if repoKey == "" {
		return fmt.Errorf("repo key cannot be empty")
	}
	if _, exists := m.Repos[repoKey]; exists {
		return existsError("repo %q already exists in mirror %q", repoKey, mirrorKey)
	}
	if err := validateMirrorRepo(mirrorKey, repoKey, repo); err != nil {
		return err
	}
	if m.Repos == nil {
		m.Repos = make(map[string]MirrorRepo)
	}
	m.Repos[repoKey] = repo
	c.Mirrors[mirrorKey] = m
	return nil
}

// UpdateMirrorRepo updates a repo in a mirror group. Returns error if not found.
func (c *Config) UpdateMirrorRepo(mirrorKey, repoKey string, repo MirrorRepo) error {
	m, ok := c.Mirrors[mirrorKey]
	if !ok {
		return notFoundError("mirror %q not found", mirrorKey)
	}
	if _, exists := m.Repos[repoKey]; !exists {
		return notFoundError("repo %q not found in mirror %q", repoKey, mirrorKey)
	}
	if err := validateMirrorRepo(mirrorKey, repoKey, repo); err != nil {
		return err
	}
	m.Repos[repoKey] = repo
	c.Mirrors[mirrorKey] = m
	return nil
}

// DeleteMirrorRepo removes a repo from a mirror group.
func (c *Config) DeleteMirrorRepo(mirrorKey, repoKey string) error {
	m, ok := c.Mirrors[mirrorKey]
	if !ok {
		return notFoundError("mirror %q not found", mirrorKey)
	}
	if _, exists := m.Repos[repoKey]; !exists {
		return notFoundError("repo %q not found in mirror %q", repoKey, mirrorKey)
	}
	delete(m.Repos, repoKey)
	c.Mirrors[mirrorKey] = m
	return nil
}

// ListMirrorRepos returns all repos for a mirror group.
func (c *Config) ListMirrorRepos(mirrorKey string) (map[string]MirrorRepo, error) {
	m, ok := c.Mirrors[mirrorKey]
	if !ok {
		return nil, notFoundError("mirror %q not found", mirrorKey)
	}
	return m.Repos, nil
}

func (c *Config) validateMirror(key string, m Mirror) error {
	if m.AccountSrc == "" {
		return fmt.Errorf("mirror %q: account_src is required", key)
	}
	if m.AccountDst == "" {
		return fmt.Errorf("mirror %q: account_dst is required", key)
	}
	if m.AccountSrc == m.AccountDst {
		return fmt.Errorf("mirror %q: account_src and account_dst must be different", key)
	}
	if _, ok := c.Accounts[m.AccountSrc]; !ok {
		return fmt.Errorf("mirror %q: references unknown account %q (account_src)", key, m.AccountSrc)
	}
	if _, ok := c.Accounts[m.AccountDst]; !ok {
		return fmt.Errorf("mirror %q: references unknown account %q (account_dst)", key, m.AccountDst)
	}
	return nil
}

func validateMirrorRepo(mirrorKey, repoKey string, repo MirrorRepo) error {
	switch repo.Direction {
	case "push", "pull":
	default:
		return fmt.Errorf("mirror %q repo %q: direction must be \"push\" or \"pull\"", mirrorKey, repoKey)
	}
	switch repo.Origin {
	case "src", "dst":
	default:
		return fmt.Errorf("mirror %q repo %q: origin must be \"src\" or \"dst\"", mirrorKey, repoKey)
	}
	return nil
}
