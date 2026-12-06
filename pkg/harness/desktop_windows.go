package harness

import "golang.org/x/sys/windows/registry"

// packageRepositoryKey is the per-user registry key, under HKCU, that holds
// one subkey per package registered for the user, named by the package
// full name. Windows removes the subkey when the package is uninstalled.
const packageRepositoryKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

// windowsPackages returns the full names of the packages registered for
// this user, or nil when the key cannot be read.
func windowsPackages() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, packageRepositoryKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer func() { _ = k.Close() }()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	return names
}
