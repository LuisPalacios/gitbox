package main

import (
	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/ops"
	"github.com/LuisPalacios/gitbox/pkg/pathkey"
)

// AccountCheckDTO is what the host knows about where an account's clones
// live, for Account check (#635). Folder paths read from ~ inside the
// host's home folder.
type AccountCheckDTO struct {
	Folders []ops.AccountFolderState `json:"folders"`
	Inside  int                      `json:"inside"`
	Outside int                      `json:"outside"`
	Blocked int                      `json:"blocked"`
	Stay    int                      `json:"stay"`
	Missing int                      `json:"missing"`
}

// AccountCheck reports the account's folders and where its clones live.
// Read-only.
func (a *sessionAPI) AccountCheck(accountKey string) (AccountCheckDTO, error) {
	return a.be().AccountCheck(accountKey)
}

// accountCheckLocal is the local backend's AccountCheck.
func (s *localSession) accountCheckLocal(accountKey string) (AccountCheckDTO, error) {
	if err := ops.ValidateAccountKey(accountKey); err != nil {
		return AccountCheckDTO{}, err
	}
	s.mu.Lock()
	cfg, err := s.cfg.Clone()
	s.mu.Unlock()
	if err != nil {
		return AccountCheckDTO{}, err
	}
	if _, ok := cfg.Accounts[accountKey]; !ok {
		return AccountCheckDTO{}, config.ErrNotFound
	}
	loc := ops.AccountLocations(cfg, accountKey)
	for i := range loc.Folders {
		loc.Folders[i].Path = pathkey.ShortHome(loc.Folders[i].Path)
	}
	return AccountCheckDTO{Folders: loc.Folders, Inside: loc.Inside, Outside: loc.Outside, Blocked: loc.Blocked, Stay: loc.Stay, Missing: loc.Missing}, nil
}
