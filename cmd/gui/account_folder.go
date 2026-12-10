package main

import (
	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/ops"
	"github.com/LuisPalacios/gitbox/pkg/pathkey"
)

// FolderMoveDTO is one account folder that a rename moves.
type FolderMoveDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// AccountRenamePlanDTO is what renaming an account does to its folder
// (#634): the warning before a rename shows it, and Edit account shows the
// folder. Paths read from ~ inside the host's home folder.
type AccountRenamePlanDTO struct {
	// Follows: the folder carries the account key and follows a new one.
	Follows bool `json:"follows"`
	// Moves are the folders that move, one per clone root where it exists.
	Moves []FolderMoveDTO `json:"moves"`
	// Target is the account folder after the rename, where new clones go.
	Target string `json:"target"`
	// Clones counts the tracked clones inside the folders that move.
	Clones int `json:"clones"`
	// Conflict is a fixed code that refuses the rename (ops.FolderExists,
	// ops.FolderOtherVolume, ops.FolderUnavailable), or "".
	Conflict string `json:"conflict"`
}

// AccountRenamePlan previews what renaming oldKey to newKey does to the
// account folder. With newKey equal to oldKey it gives the folder as it
// is. Read-only.
func (a *sessionAPI) AccountRenamePlan(oldKey, newKey string) (AccountRenamePlanDTO, error) {
	return a.be().AccountRenamePlan(oldKey, newKey)
}

// accountRenamePlanLocal is the local backend's AccountRenamePlan.
func (s *localSession) accountRenamePlanLocal(oldKey, newKey string) (AccountRenamePlanDTO, error) {
	if err := ops.ValidateAccountKey(oldKey); err != nil {
		return AccountRenamePlanDTO{}, err
	}
	if err := ops.ValidateAccountKey(newKey); err != nil {
		return AccountRenamePlanDTO{}, err
	}
	s.mu.Lock()
	cfg, err := s.cfg.Clone()
	s.mu.Unlock()
	if err != nil {
		return AccountRenamePlanDTO{}, err
	}
	acct, ok := cfg.Accounts[oldKey]
	if !ok {
		return AccountRenamePlanDTO{}, config.ErrNotFound
	}
	// A rename that stopped halfway resumes from what it already moved.
	resuming := acct.CredentialTransition != nil && acct.CredentialTransition.RenameTo == newKey
	plan := ops.PlanAccountFolder(cfg, oldKey, newKey, resuming)
	dto := AccountRenamePlanDTO{
		Follows:  plan.Follows,
		Moves:    []FolderMoveDTO{},
		Target:   pathkey.ShortHome(plan.Target),
		Clones:   plan.Clones,
		Conflict: plan.Conflict,
	}
	for _, m := range plan.Moves {
		if !m.Done {
			dto.Moves = append(dto.Moves, FolderMoveDTO{From: pathkey.ShortHome(m.From), To: pathkey.ShortHome(m.To)})
		}
	}
	return dto, nil
}
