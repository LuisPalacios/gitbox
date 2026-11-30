//go:build darwin && cgo && !gitboxserver

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework CoreFoundation
#import <Cocoa/Cocoa.h>

// gitboxTitleBarAction copies AppleActionOnDoubleClick into buf as the
// application sees it: its own domain, the global one and the registered
// defaults, the lookup AppKit makes. It returns 0 when the key is unset.
static int gitboxTitleBarAction(char *buf, int size) {
	CFPreferencesAppSynchronize(kCFPreferencesCurrentApplication);
	CFPropertyListRef v = CFPreferencesCopyAppValue(CFSTR("AppleActionOnDoubleClick"), kCFPreferencesCurrentApplication);
	if (v == NULL) return 0;
	int ok = CFGetTypeID(v) == CFStringGetTypeID() && CFStringGetCString((CFStringRef)v, buf, size, kCFStringEncodingUTF8);
	CFRelease(v);
	return ok;
}

// gitboxTitleBarLegacyMinimize reads the legacy AppleMiniaturizeOnDoubleClick.
static int gitboxTitleBarLegacyMinimize(void) {
	return CFPreferencesGetAppBooleanValue(CFSTR("AppleMiniaturizeOnDoubleClick"), kCFPreferencesCurrentApplication, NULL);
}

// gitboxFillWindow fills the screen with the window, as the title bar's
// Fill does. macOS has no public API for it: _zoomFill: is AppKit's private
// Window > Fill action, so it is called only when the window responds to
// it, and a window that does not zooms instead. AppKit runs on the main
// thread.
static void gitboxFillWindow(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = [NSApp keyWindow] ?: [NSApp mainWindow];
		if (w == nil) return;
		SEL fill = NSSelectorFromString(@"_zoomFill:");
		if ([w respondsToSelector:fill]) {
			#pragma clang diagnostic push
			#pragma clang diagnostic ignored "-Warc-performSelector-leaks"
			[w performSelector:fill withObject:nil];
			#pragma clang diagnostic pop
		} else {
			[w zoom:nil];
		}
	});
}
*/
import "C"

import "unsafe"

// nativeTitleBarPrefs reads the system's title bar preferences.
func nativeTitleBarPrefs() (titleBarPrefs, bool) {
	var buf [64]C.char
	set := C.gitboxTitleBarAction(&buf[0], C.int(len(buf))) != 0
	p := titleBarPrefs{ActionSet: set, LegacyMinimize: C.gitboxTitleBarLegacyMinimize() != 0}
	if set {
		p.Action = C.GoString((*C.char)(unsafe.Pointer(&buf[0])))
	}
	return p, true
}

// fillWindow fills the screen with the window (gitboxFillWindow).
func fillWindow() { C.gitboxFillWindow() }
