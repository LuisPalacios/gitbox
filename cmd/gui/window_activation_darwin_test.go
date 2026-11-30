//go:build darwin && cgo && !gitboxserver

package main

// activateForTest runs what the macOS observer runs on an activation.
func activateForTest() { gitboxAppActivated() }
