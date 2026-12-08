package git

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/LuisPalacios/gitbox/pkg/pathkey"
)

// Folder fences. A git command keeps its working directory open while it
// runs, and Windows refuses to delete a folder that a process works in: a
// delete that raced the History graph or a status read removed the clone's
// contents and then failed on the empty folder. Fence stops the runner's
// own commands in a folder before it is deleted and keeps new ones out
// until the delete ends.

// fencedError refuses a command whose folder is being deleted. It reads
// as a cancellation, so the caller reports it as one and retries later.
type fencedError struct{}

func (fencedError) Error() string { return "git work in this folder stopped for a delete" }
func (fencedError) Unwrap() error { return context.Canceled }

// activeCommand is a command the runner started, by working directory.
type activeCommand struct {
	dir    string
	cancel context.CancelFunc
	done   chan struct{}
}

var fences = struct {
	sync.Mutex
	folders map[string]int // fenced comparison key -> holders
	running map[*activeCommand]struct{}
}{folders: map[string]int{}, running: map[*activeCommand]struct{}{}}

// folderKey is the comparison key of dir, made absolute.
func folderKey(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return pathkey.Compare(dir)
}

// within reports whether key names folder or something inside it.
func within(key, folder string) bool {
	rel, err := filepath.Rel(folder, key)
	return err == nil && filepath.IsLocal(rel)
}

// enter registers a command about to start in dir, or refuses it when dir
// is fenced. The returned context is cancelled when a fence goes up over
// dir; leave must run when the command has ended.
func enter(ctx context.Context, dir string) (context.Context, func(), error) {
	if dir == "" {
		return ctx, func() {}, nil
	}
	fences.Lock()
	defer fences.Unlock()
	if len(fences.folders) > 0 {
		key := folderKey(dir)
		for folder := range fences.folders {
			if within(key, folder) {
				return ctx, nil, fencedError{}
			}
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	c := &activeCommand{dir: dir, cancel: cancel, done: make(chan struct{})}
	fences.running[c] = struct{}{}
	return ctx, func() {
		fences.Lock()
		delete(fences.running, c)
		fences.Unlock()
		cancel()
		close(c.done)
	}, nil
}

// Fence stops the runner's commands working in folder or below it, waits
// for them to end, and refuses new ones there until release runs. It
// returns ctx's error when the commands do not end in time; the fence is
// lifted then. Processes that git leaves behind on purpose (a background
// gc) are not tracked.
func Fence(ctx context.Context, folder string) (release func(), err error) {
	key := folderKey(folder)
	fences.Lock()
	fences.folders[key]++
	var waits []chan struct{}
	for c := range fences.running {
		if within(folderKey(c.dir), key) {
			c.cancel()
			waits = append(waits, c.done)
		}
	}
	fences.Unlock()

	var once sync.Once
	release = func() {
		once.Do(func() {
			fences.Lock()
			if fences.folders[key]--; fences.folders[key] <= 0 {
				delete(fences.folders, key)
			}
			fences.Unlock()
		})
	}
	for _, done := range waits {
		select {
		case <-done:
		case <-ctx.Done():
			release()
			return nil, ctx.Err()
		}
	}
	return release, nil
}
