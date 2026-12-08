package git

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// blockingGit starts, through the real runner, a git command that keeps
// running in dir until it is stopped, and returns its error channel.
func blockingGit(t *testing.T, dir string) <-chan error {
	t.Helper()
	input, feed := io.Pipe()
	t.Cleanup(func() { _ = feed.Close() })
	done := make(chan error, 1)
	go func() {
		_, err := execRunner{}.Run(context.Background(), Request{Dir: dir, Args: []string{"cat-file", "--batch"}, Stdin: input})
		done <- err
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		fences.Lock()
		n := len(fences.running)
		fences.Unlock()
		if n > 0 {
			return done
		}
		if time.Now().After(deadline) {
			t.Fatal("the command never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFenceStopsCommandsInFolderAndRefusesNewOnes(t *testing.T) {
	clone := filepath.Join(t.TempDir(), "clone")
	other := filepath.Join(t.TempDir(), "other")
	for _, dir := range []string{clone, other} {
		if _, err := (execRunner{}).Run(context.Background(), Request{Args: []string{"init", "--quiet", dir}}); err != nil {
			t.Fatal(err)
		}
	}
	running := blockingGit(t, clone)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	release, err := Fence(ctx, clone)
	if err != nil {
		t.Fatalf("Fence: %v", err)
	}
	select {
	case err := <-running:
		if err == nil {
			t.Fatal("the command in the fenced folder finished normally")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the command in the fenced folder kept running")
	}

	// A new command in the clone, or below it, does not start.
	for _, dir := range []string{clone, filepath.Join(clone, ".git")} {
		_, err := execRunner{}.Run(context.Background(), Request{Dir: dir, Args: []string{"status"}})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: want a refused command, got %v", dir, err)
		}
		if code := failure(context.Background(), "status", err, Result{}, nil).Code; code != CodeCancelled {
			t.Fatalf("refusal classified as %q", code)
		}
	}
	// Other folders keep working.
	if _, err := (execRunner{}).Run(context.Background(), Request{Dir: other, Args: []string{"status"}}); err != nil {
		t.Fatalf("other folder: %v", err)
	}
	// Windows lets the folder go once its commands stopped.
	if err := os.RemoveAll(clone); err != nil {
		t.Fatalf("RemoveAll after the fence: %v", err)
	}

	release()
	release() // idempotent
	if err := os.MkdirAll(clone, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := (execRunner{}).Run(context.Background(), Request{Dir: clone, Args: []string{"--version"}}); err != nil {
		t.Fatalf("command after release: %v", err)
	}
}

func TestFenceGivesUpWhenCommandsDoNotEnd(t *testing.T) {
	dir := t.TempDir()
	// A registered command that ignores its cancellation.
	_, leave, err := enter(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer leave()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := Fence(ctx, dir); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want the deadline, got %v", err)
	}
	// The failed fence is lifted.
	if _, leave2, err := enter(context.Background(), dir); err != nil {
		t.Fatalf("folder still fenced: %v", err)
	} else {
		leave2()
	}
}
