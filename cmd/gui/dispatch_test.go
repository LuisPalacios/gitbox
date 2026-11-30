package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/LuisPalacios/gitbox/pkg/config"
)

// inUse reports the global slots and the slots of host in use.
func (d *fetchDispatcher) inUse(host string) (global, perHost int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.global, d.perHost[host]
}

func TestDispatchCancelWhileWaitingForHost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d fetchDispatcher
		host := "same.example"
		var releases []func()
		for range fetchPerHostConcurrency {
			release, _, err := d.acquire(t.Context(), host, fetchPerHostConcurrency)
			if err != nil {
				t.Fatal(err)
			}
			releases = append(releases, release)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() {
			release, _, err := d.acquire(ctx, host, fetchPerHostConcurrency)
			if release != nil {
				release()
			}
			done <- err
		}()
		synctest.Wait()
		if got, _ := d.inUse(host); got != fetchPerHostConcurrency {
			t.Errorf("waiter took a global slot: %d occupied, want %d", got, fetchPerHostConcurrency)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("host waiter returned %v, want context.Canceled", err)
		}
		for _, release := range releases {
			release()
		}
	})
}

func TestDispatchCancelWhileWaitingForGlobalSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d fetchDispatcher
		var releases []func()
		for i := range fetchAllConcurrency {
			release, _, err := d.acquire(t.Context(), fmt.Sprintf("host-%d.example", i), fetchPerHostConcurrency)
			if err != nil {
				t.Fatal(err)
			}
			releases = append(releases, release)
		}
		ctx, cancel := context.WithCancel(t.Context())
		host := "queued.example"
		done := make(chan error, 1)
		go func() {
			release, _, err := d.acquire(ctx, host, fetchPerHostConcurrency)
			if release != nil {
				release()
			}
			done <- err
		}()
		synctest.Wait()
		if _, got := d.inUse(host); got != 1 {
			t.Fatalf("waiter has %d host slots before cancellation, want one", got)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("global waiter returned %v, want context.Canceled", err)
		}
		if _, got := d.inUse(host); got != 0 {
			t.Errorf("cancelled waiter left %d host slots occupied", got)
		}
		for _, release := range releases {
			release()
		}
	})
}

func TestDispatchHostname(t *testing.T) {
	for _, tt := range []struct{ url, want string }{
		{"https://EXample.COM.:8443/path", "example.com"},
		{"http://example.com/org", "example.com"},
		{"https://[2001:DB8::1]:8443/", "2001:db8::1"},
		{"file:///tmp/clone", ""},
		{"https://[", ""},
		{"", ""},
	} {
		if got := fetchHostname(tt.url); got != tt.want {
			t.Errorf("fetchHostname(%q) = %q, want %q", tt.url, got, tt.want)
		}
	}
}

func TestHostFetchLimit(t *testing.T) {
	cfg := &config.Config{Accounts: map[string]config.Account{
		"unset":  {URL: "https://shared.example"},
		"four":   {URL: "https://SHARED.example.:8443", FetchConcurrency: 4},
		"three":  {URL: "https://shared.example/org", FetchConcurrency: 3},
		"alone":  {URL: "https://alone.example", FetchConcurrency: 5},
		"greedy": {URL: "https://greedy.example", FetchConcurrency: 99},
		"zero":   {URL: "https://zero.example", FetchConcurrency: 0},
	}}
	for _, tt := range []struct {
		host string
		want int
	}{
		{"shared.example", 3}, // the stricter setting; the unset account does not count
		{"alone.example", 5},
		{"greedy.example", fetchAllConcurrency}, // the global cap bounds a setting
		{"zero.example", fetchPerHostConcurrency},
		{"other.example", fetchPerHostConcurrency},
	} {
		if got := hostFetchLimit(cfg, tt.host); got != tt.want {
			t.Errorf("hostFetchLimit(%s) = %d, want %d", tt.host, got, tt.want)
		}
	}
	if got := hostFetchLimit(nil, "any.example"); got != fetchPerHostConcurrency {
		t.Errorf("without a config: %d, want the default %d", got, fetchPerHostConcurrency)
	}
}

// An account limit of N lets N transfers run against its server and holds
// the N+1st, while the global cap still bounds every host together.
func TestDispatchAccountLimitAndGlobalCap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var d fetchDispatcher
		cfg := &config.Config{Accounts: map[string]config.Account{
			"one":  {URL: "https://one.example", FetchConcurrency: 1},
			"wide": {URL: "https://wide.example", FetchConcurrency: fetchAllConcurrency},
		}}
		var running atomic.Int32
		start := func(account string) chan struct{} {
			stop := make(chan struct{})
			go func() {
				release, _, err := d.acquireFor(t.Context(), cfg, cfg.Accounts[account])
				if err != nil {
					return
				}
				running.Add(1)
				<-stop
				running.Add(-1)
				release()
			}()
			return stop
		}
		var stops []chan struct{}
		for range 3 {
			stops = append(stops, start("one"))
		}
		synctest.Wait()
		if got, host := d.inUse("one.example"); running.Load() != 1 || got != 1 || host != 1 {
			t.Fatalf("limit 1: %d running, %d global, %d host slots", running.Load(), got, host)
		}
		for range fetchAllConcurrency {
			stops = append(stops, start("wide"))
		}
		synctest.Wait()
		if got, _ := d.inUse("wide.example"); running.Load() != fetchAllConcurrency || got != fetchAllConcurrency {
			t.Fatalf("global cap: %d running, %d global slots, want %d", running.Load(), got, fetchAllConcurrency)
		}
		for _, stop := range stops {
			close(stop)
		}
		synctest.Wait()
		if got, host := d.inUse("one.example"); running.Load() != 0 || got != 0 || host != 0 {
			t.Fatalf("after release: %d running, %d global, %d host slots", running.Load(), got, host)
		}
	})
}

// The schema's limit for fetch_concurrency, and the account editor's, is
// the global cap: a setting above it would change nothing.
func TestSchemaFetchConcurrencyMatchesGlobalCap(t *testing.T) {
	editor, err := os.ReadFile(filepath.Join("frontend", "src", "lib", "modals", "EditAccountModal.svelte"))
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("const maxFetchConcurrency = %d;", fetchAllConcurrency); !strings.Contains(string(editor), want) {
		t.Errorf("the account editor does not offer up to the global cap: want %q", want)
	}
	if want := fmt.Sprintf("const defaultFetchConcurrency = %d;", fetchPerHostConcurrency); !strings.Contains(string(editor), want) {
		t.Errorf("the account editor names another default than the dispatcher's: want %q", want)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "json", "gitbox.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Accounts struct {
				AdditionalProperties struct {
					Properties map[string]struct {
						Minimum *int `json:"minimum"`
						Maximum *int `json:"maximum"`
					} `json:"properties"`
				} `json:"additionalProperties"`
			} `json:"accounts"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	p, ok := schema.Properties.Accounts.AdditionalProperties.Properties["fetch_concurrency"]
	if !ok || p.Minimum == nil || p.Maximum == nil || *p.Minimum != 1 || *p.Maximum != fetchAllConcurrency {
		t.Fatalf("fetch_concurrency schema = %+v, want 1..%d", p, fetchAllConcurrency)
	}
}
