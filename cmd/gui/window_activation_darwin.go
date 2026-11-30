//go:build darwin && cgo && !gitboxserver

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

extern void gitboxAppActivated(void);

// gitboxObserveActivation registers the observer of the app's activation.
// The notification center takes it from any thread, and the block runs on
// the main queue, where it only hands the news to Go.
static void gitboxObserveActivation(void) {
	[[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationDidBecomeActiveNotification
		object:nil queue:[NSOperationQueue mainQueue] usingBlock:^(NSNotification *note) {
			gitboxAppActivated();
		}];
}
*/
import "C"

// observeAppActivation registers the macOS observer (window_activation.go).
func observeAppActivation() { C.gitboxObserveActivation() }

// gitboxAppActivated runs on the main thread for each activation of the
// app. It must not block it.
//
//export gitboxAppActivated
func gitboxAppActivated() {
	select {
	case activations <- struct{}{}:
	default:
	}
}
