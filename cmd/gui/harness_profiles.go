package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/ghcli"
	"github.com/LuisPalacios/gitbox/pkg/harness"
	"github.com/LuisPalacios/gitbox/pkg/launch"
)

// Launching as the clone's account (#520): the GitHub CLI check and the
// per-account harness profiles.

// harnessEnv returns the variables a launch of command gets for the
// account: its harness profile's config folder, or none. An empty
// accountKey (a folder no account owns) has none.
func (s *localSession) harnessEnv(accountKey, command string) ([]launch.EnvVar, error) {
	if accountKey == "" {
		return nil, nil
	}
	s.mu.Lock()
	acct, ok := s.cfg.Accounts[accountKey]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("account %q not found", accountKey)
	}
	v, ok, err := harness.ProfileFor(acct.HarnessProfiles, command)
	if err != nil || !ok {
		return nil, err
	}
	return []launch.EnvVar{{Name: v.Name, Value: v.Folder}}, nil
}

// harnessProfileIssues reports, per account, the harness profiles whose
// folder is missing or invalid on this host, so the account settings and
// the account view flag them before a launch (#520). nil when none is.
func harnessProfileIssues(accounts map[string]config.Account) map[string]map[string]string {
	var out map[string]map[string]string
	for key, acct := range accounts {
		issues := harness.ProfileIssues(acct.HarnessProfiles)
		if len(issues) == 0 {
			continue
		}
		if out == nil {
			out = map[string]map[string]string{}
		}
		row := make(map[string]string, len(issues))
		for harnessKey, issue := range issues {
			row[harnessKey] = string(issue)
		}
		out[key] = row
	}
	return out
}

// sanitizeProfileIssues keeps, from an untrusted host, only the issues of
// accounts the config lists, with a value this build knows.
func sanitizeProfileIssues(dto *ConfigDTO) {
	for key, row := range dto.HarnessProfileIssues {
		if _, ok := dto.Accounts[key]; !ok {
			delete(dto.HarnessProfileIssues, key)
			continue
		}
		for harnessKey, issue := range row {
			known := issue == string(harness.IssueMissing) || issue == string(harness.IssueInvalid)
			if !known || len(harnessKey) > 64 {
				delete(row, harnessKey)
			}
		}
		if len(row) == 0 {
			delete(dto.HarnessProfileIssues, key)
		}
	}
}

// HarnessProfileTarget is a catalog harness that can have a per-account
// profile: the profile key (its command), its name and the variable it
// reads.
type HarnessProfileTarget struct {
	Command  string `json:"command"`
	Name     string `json:"name"`
	Variable string `json:"variable"`
}

// HarnessProfileTargets lists the catalog harnesses that take a
// configuration folder, for the account settings. The catalog is embedded
// in this build, the same as the host's, so it never asks the backend.
func (a *App) HarnessProfileTargets() []HarnessProfileTarget {
	tools := harness.ProfileTools()
	out := make([]HarnessProfileTarget, 0, len(tools))
	for _, tool := range tools {
		out = append(out, HarnessProfileTarget{Command: tool.Command, Name: tool.Name, Variable: tool.ConfigDirVar})
	}
	return out
}

// GitHubCLICheck says whether the GitHub CLI on the host that holds a clone
// is active as another account than the clone's. It holds names only: the
// host, gh's active login and the account's username.
type GitHubCLICheck struct {
	Host     string `json:"host,omitempty"`
	Active   string `json:"active,omitempty"`
	Username string `json:"username,omitempty"`
	Mismatch bool   `json:"mismatch"`
}

// CheckGitHubCLIAccount compares the GitHub CLI's active account for the
// account's host with the account's username, on the host that holds the
// account's clones (#520). A launch never waits for it: the window asks
// after the terminal or harness started, and shows a notice on a mismatch.
func (a *sessionAPI) CheckGitHubCLIAccount(accountKey string) (GitHubCLICheck, error) {
	return a.be().CheckGitHubCLIAccount(accountKey)
}

// ghLookPath finds gh on this host, and ghActive asks it for its active
// account. Tests replace them.
var (
	ghLookPath = lookPathWithBrewPATH
	ghActive   = ghcli.ActiveAccount
)

// checkGitHubCLIAccountLocal is the local backend's CheckGitHubCLIAccount.
// It runs only `gh config get --host <host> user` (pkg/ghcli). A non-GitHub
// account, a missing gh, a host gh has no login for, or any unexpected
// answer gives an empty check: no mismatch, no detail.
func (s *localSession) checkGitHubCLIAccountLocal(accountKey string) (GitHubCLICheck, error) {
	s.mu.Lock()
	var acct config.Account
	ok := false
	if s.cfg != nil {
		acct, ok = s.cfg.Accounts[accountKey]
	}
	s.mu.Unlock()
	if !ok {
		return GitHubCLICheck{}, fmt.Errorf("account %q not found", accountKey)
	}
	if !strings.EqualFold(acct.Provider, "github") || acct.Username == "" {
		return GitHubCLICheck{}, nil
	}
	u, err := url.Parse(acct.URL)
	if err != nil || u.Hostname() == "" {
		return GitHubCLICheck{}, nil
	}
	host := strings.ToLower(u.Hostname())
	gh, err := ghLookPath("gh")
	if err != nil {
		return GitHubCLICheck{}, nil
	}
	active, ok := ghActive(context.Background(), gh, host)
	if !ok {
		return GitHubCLICheck{}, nil
	}
	c := ghcli.Compare(host, active, acct.Username)
	return GitHubCLICheck{Host: c.Host, Active: c.Active, Username: c.Username, Mismatch: c.Mismatch}, nil
}

// sanitizeGitHubCLICheck keeps a check from an untrusted host only when
// every name has the shape gh and GitHub give it.
func sanitizeGitHubCLICheck(c GitHubCLICheck) GitHubCLICheck {
	if c == (GitHubCLICheck{}) {
		return c
	}
	_, activeOK := ghcli.ParseActiveUser([]byte(c.Active))
	_, userOK := ghcli.ParseActiveUser([]byte(c.Username))
	if !activeOK || !userOK || !ghcli.ValidHost(c.Host) {
		return GitHubCLICheck{}
	}
	c.Mismatch = !strings.EqualFold(c.Active, c.Username)
	return c
}
