package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/LuisPalacios/gitbox/pkg/config"
	"github.com/LuisPalacios/gitbox/pkg/credential"
)

// The session's API tokens (#435): one helper resolves an account's token
// for the upstream existence probe, the PR refresh and the quick check, and
// keeps it per account. It keeps a token, or a definite "no token
// configured" (credential.ErrTokenNotConfigured), while the account's credential revision
// and its credential file stay the same, for apiTokenTTL at most. It never
// keeps a failed lookup, such as a GCM helper that timed out or a locked
// keychain: the next caller asks again. The cache lives in memory only.

// apiTokenEntry is one account's resolved token.
type apiTokenEntry struct {
	token    string
	err      error
	revision uint64
	file     os.FileInfo
	at       time.Time
}

// credentialFileInfo is the identity of an account's credential file, nil
// when it has none.
func credentialFileInfo(key string) os.FileInfo {
	info, err := os.Stat(credential.CredentialFilePath(key))
	if err != nil {
		return nil
	}
	return info
}

// sameCredentialFile reports whether two reads of a credential file saw the
// same file, without reading or keeping the token. Atomic writes may
// replace the file even when its size and timestamp match.
func sameCredentialFile(before, after os.FileInfo) bool {
	if before == nil || after == nil {
		return before == nil && after == nil
	}
	return os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

// apiToken returns the API token of account key, acct, from the cache when
// it is still valid. A resolution the caller cancelled is not kept.
func (s *localSession) apiToken(ctx context.Context, key string, acct config.Account) (string, error) {
	resolve := func(ctx context.Context) (string, error) {
		token, _, err := credential.ResolveAPITokenContext(ctx, acct, key)
		return token, err
	}
	if s.refreshHooks != nil && s.refreshHooks.token != nil {
		resolve = func(ctx context.Context) (string, error) { return s.refreshHooks.token(ctx, key) }
	}
	s.mu.Lock()
	revision := s.credentialRevision[key]
	s.mu.Unlock()
	file := credentialFileInfo(key)
	s.tokenMu.Lock()
	cached, ok := s.apiTokens[key]
	s.tokenMu.Unlock()
	if ok && cached.revision == revision && sameCredentialFile(cached.file, file) && time.Since(cached.at) < apiTokenTTL {
		return cached.token, cached.err
	}
	token, err := resolve(ctx)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil && !errors.Is(err, credential.ErrTokenNotConfigured) {
		return "", err // transient: not kept
	}
	s.tokenMu.Lock()
	if s.apiTokens == nil {
		s.apiTokens = make(map[string]apiTokenEntry)
	}
	s.apiTokens[key] = apiTokenEntry{token: token, err: err, revision: revision, file: file, at: time.Now()}
	s.tokenMu.Unlock()
	return token, err
}
