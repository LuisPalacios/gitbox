//go:build !windows

package ops

// transientRemoveError is false where an emptied folder is not held by
// other processes.
func transientRemoveError(error) bool { return false }
