package main

import (
	"context"
	"maps"
	"slices"
	"sync"
)

// The app's activation (#436). macOS delivers neither the click that
// activates the app nor a focus event to the page, and document.hasFocus()
// stays false: an away window would stay away while in use. The app's
// activation notification is the signal there (window_activation_darwin.go);
// the window sends it to the page as window:activated, which lib/away.ts
// takes as it takes focus. On other platforms the DOM events suffice and
// nothing is observed.

// activations carries each activation from the native observer to the
// process's dispatcher. It never blocks the main thread: an activation
// while one waits is the same news.
var activations = make(chan struct{}, 1)

// activationWatchers are the windows told of each activation; a process
// has one, a test binary many.
var activationWatchers struct {
	once sync.Once
	mu   sync.Mutex
	next int
	tell map[int]func()
}

// watchAppActivation tells the page of each activation of the app until
// ctx ends. The first call observes the activation, once per process, and
// starts the dispatcher.
func (a *App) watchAppActivation(ctx context.Context) {
	w := &activationWatchers
	w.once.Do(func() {
		w.tell = map[int]func(){}
		observeAppActivation()
		go func() {
			for range activations {
				w.mu.Lock()
				tell := slices.Collect(maps.Values(w.tell))
				w.mu.Unlock()
				for _, f := range tell {
					f()
				}
			}
		}()
	})
	w.mu.Lock()
	id := w.next
	w.next++
	w.tell[id] = func() { emit(a.newOperation(), "window:activated", any(nil)) }
	w.mu.Unlock()
	context.AfterFunc(ctx, func() {
		w.mu.Lock()
		delete(w.tell, id)
		w.mu.Unlock()
	})
}
