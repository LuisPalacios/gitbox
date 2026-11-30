package main

import (
	"context"
	"testing"
	"time"
)

// Each activation of the app reaches the page as one window:activated,
// and the watcher ends with its context (#436).
func TestAppActivationReachesThePage(t *testing.T) {
	sink := &refreshTestEvents{}
	a := newTestApp(withEvents(sink))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.watchAppActivation(ctx)
	waitFor := func(n int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for len(sink.named("window:activated")) < n {
			if time.Now().After(deadline) {
				t.Fatalf("got %d window:activated, want %d", len(sink.named("window:activated")), n)
			}
			time.Sleep(time.Millisecond)
		}
	}
	activateForTest()
	waitFor(1)
	activateForTest()
	waitFor(2)
	cancel()
}
