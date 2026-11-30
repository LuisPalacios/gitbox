//go:build (!darwin || !cgo) && !gitboxserver

package main

// nativeTitleBarPrefs reports no title bar to follow: Windows and Linux
// keep their native frame, and a macOS build without cgo has no window.
func nativeTitleBarPrefs() (titleBarPrefs, bool) { return titleBarPrefs{}, false }

// fillWindow has nothing to fill outside macOS.
func fillWindow() {}
