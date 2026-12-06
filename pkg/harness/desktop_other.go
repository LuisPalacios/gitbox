//go:build !windows

package harness

// windowsPackages has no packages to list outside Windows.
func windowsPackages() []string { return nil }
