package main

import (
	"slices"

	"github.com/LuisPalacios/gitbox/pkg/credential"
)

// refreshCredentialAudit performs filesystem inspection outside the config lock.
// A separate lock prevents concurrent System check requests from caching stale results.
func (s *localSession) refreshCredentialAudit() []credential.Finding {
	s.credentialAuditMu.Lock()
	defer s.credentialAuditMu.Unlock()
	findings := credential.AuditCredentialDir()
	s.mu.Lock()
	s.credentialFindings = slices.Clone(findings)
	s.mu.Unlock()
	return findings
}
