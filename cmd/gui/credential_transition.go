package main

import (
	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
	"github.com/LuisPalacios/gitbox/pkg/ops"
)

// editableConfig is a copy of the config for work that saves through
// commitConfig later, or why saving is refused.
func (s *localSession) editableConfig() (*config.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.saveRefused(); err != nil {
		return nil, err
	}
	return s.cfg.Clone()
}

func (s *localSession) renameAccountLocal(oldKey, newKey string) (ops.StepReport, error) {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(oldKey)
	s.invalidateCredential(newKey)
	defer s.invalidateCredential(oldKey)
	defer s.invalidateCredential(newKey)

	cfg, err := s.editableConfig()
	if err != nil {
		return ops.StepReport{}, err
	}
	return ops.RenameAccount(s.refreshContext(), cfg, oldKey, newKey, ops.TransitionOwner{
		Commit: func(change func(*config.Config) error) (*config.Config, error) {
			saved, err := s.commitConfig(change)
			if err == nil {
				if _, oldExists := saved.Accounts[oldKey]; oldExists {
					return saved, nil
				}
				s.mu.Lock()
				s.renamePRAccountLocked(oldKey, newKey)
				s.mu.Unlock()
			}
			return saved, err
		},
		Repair: s.repairUnderMaintenance,
	})
}

func (s *localSession) changeCredentialTypeLocal(key, typ, token string) (ops.StepReport, error) {
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	s.invalidateCredential(key)
	defer s.invalidateCredential(key)

	cfg, err := s.editableConfig()
	if err != nil {
		return ops.StepReport{}, err
	}
	return ops.ChangeCredentialType(s.refreshContext(), cfg, key, typ, token, ops.TransitionOwner{
		Commit: s.commitConfig,
		Repair: s.repairUnderMaintenance,
		PrepareGCM: func(cfg *config.Config, acct config.Account) (string, error) {
			if _, err := credential.FixGlobalGCMConfig(cfg); err != nil {
				return "", err
			}
			return signInGCM(acct, &cfg.Global)
		},
	})
}
