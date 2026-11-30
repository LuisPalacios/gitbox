package config

import (
	"strings"
	"testing"
)

const fetchConcurrencyJSON = `{
    "version": 5,
    "global": {"roots": ["~/git"]},
    "accounts": {
        "limited": {"provider": "github", "url": "https://github.com", "username": "u", "name": "U", "email": "u@example.com", "fetch_concurrency": 3},
        "plain": {"provider": "gitea", "url": "https://git.example.org", "username": "u", "name": "U", "email": "u@example.com"}
    },
    "sources": {}
}`

// fetch_concurrency is optional: it loads and saves as written, and a
// config without it loads and saves as before.
func TestAccountFetchConcurrencyRoundTrip(t *testing.T) {
	cfg, err := Parse([]byte(fetchConcurrencyJSON))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Accounts["limited"].FetchConcurrency; got != 3 {
		t.Fatalf("fetch_concurrency = %d, want 3", got)
	}
	if got := cfg.Accounts["plain"].FetchConcurrency; got != 0 {
		t.Fatalf("an account without the key reads %d, want 0", got)
	}
	data, err := Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), `"fetch_concurrency"`); n != 1 || !strings.Contains(string(data), `"fetch_concurrency": 3`) {
		t.Fatalf("saved %d fetch_concurrency keys, want only the limited account's:\n%s", n, data)
	}
}

func TestAccountFetchConcurrencyRejectsNegative(t *testing.T) {
	cfg, err := Parse([]byte(fetchConcurrencyJSON))
	if err != nil {
		t.Fatal(err)
	}
	acct := cfg.Accounts["plain"]
	acct.FetchConcurrency = -1
	if err := cfg.UpdateAccount("plain", acct); err == nil {
		t.Fatal("a negative fetch_concurrency was accepted")
	}
}
