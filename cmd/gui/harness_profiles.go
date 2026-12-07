package main

import (
	"fmt"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/harness"
	"github.com/LuisPalacios/gitbox/pkg/launch"
)

// Launching as the clone's account (#520): the per-account harness
// profiles.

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
