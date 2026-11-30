//go:build !darwin || !cgo || gitboxserver

package main

// observeAppActivation observes nothing: outside macOS the page gets its
// focus events (window_activation.go), and gitbox-server has no window.
func observeAppActivation() {}
