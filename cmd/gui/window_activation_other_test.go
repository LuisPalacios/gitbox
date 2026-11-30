//go:build !darwin || !cgo || gitboxserver

package main

// activateForTest stands in for an activation where nothing observes one.
func activateForTest() {
	select {
	case activations <- struct{}{}:
	default:
	}
}
