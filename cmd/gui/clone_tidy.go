package main

import (
	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/ops"
	"github.com/LuisPalacios/gitbox/pkg/pathkey"
)

// CloneTidyDTO is one clone outside its account's folder (#635), as the
// Tidy up window lists it. Paths read from ~ inside the host's home folder.
type CloneTidyDTO struct {
	Source string `json:"source"`
	Repo   string `json:"repo"`
	From   string `json:"from"`
	To     string `json:"to"`
	// Reason is a fixed code that keeps the clone where it is
	// (ops.FolderExists, ops.FolderOtherVolume, ops.FolderUnavailable,
	// ops.FolderInUse), or "".
	Reason string `json:"reason,omitempty"`
}

// CloneTidyPlan lists the account's clones outside its folder, narrowed to
// repos ("source/repo") when it names any. Read-only.
func (a *sessionAPI) CloneTidyPlan(accountKey string, repos []string) ([]CloneTidyDTO, error) {
	return a.be().CloneTidyPlan(accountKey, repos)
}

// TidyClones moves the account's clones named by repos into its folder and
// reports each one.
func (a *sessionAPI) TidyClones(accountKey string, repos []string) ([]ops.CloneTidyResult, error) {
	return a.be().TidyClones(accountKey, repos)
}

// cloneTidyPlanLocal is the local backend's CloneTidyPlan.
func (s *localSession) cloneTidyPlanLocal(accountKey string, repos []string) ([]CloneTidyDTO, error) {
	if err := ops.ValidateAccountKey(accountKey); err != nil {
		return nil, err
	}
	s.mu.Lock()
	cfg, err := s.cfg.Clone()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if _, ok := cfg.Accounts[accountKey]; !ok {
		return nil, config.ErrNotFound
	}
	out := []CloneTidyDTO{}
	for _, c := range ops.PlanCloneTidy(cfg, accountKey, repos) {
		reason := c.Reason
		if reason == "" && s.refuseBusyDeletion(c.From) != nil {
			reason = ops.FolderInUse
		}
		out = append(out, CloneTidyDTO{Source: c.Source, Repo: c.Repo, From: pathkey.ShortHome(c.From), To: pathkey.ShortHome(c.To), Reason: reason})
	}
	return out, nil
}

// tidyClonesLocal is the local backend's TidyClones. It holds the account
// maintenance lock, so no fetch, pull or clone starts in a clone that moves.
func (s *localSession) tidyClonesLocal(accountKey string, repos []string) ([]ops.CloneTidyResult, error) {
	if err := ops.ValidateAccountKey(accountKey); err != nil {
		return nil, err
	}
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	cfg, err := s.editableConfig()
	if err != nil {
		return nil, err
	}
	if _, ok := cfg.Accounts[accountKey]; !ok {
		return nil, config.ErrNotFound
	}
	return ops.TidyClones(s.refreshContext(), cfg, accountKey, repos, ops.TransitionOwner{
		Commit:  s.commitConfig,
		Quiesce: s.quiesceFolder,
	}), nil
}
