//go:build !windows

package ops

import (
	"os"
	"syscall"
)

// sameVolume reports whether two existing paths live on one filesystem. A
// folder on another device is a mount point, which a rename cannot move.
func sameVolume(a, b os.FileInfo) bool {
	sa, okA := a.Sys().(*syscall.Stat_t)
	sb, okB := b.Sys().(*syscall.Stat_t)
	return !okA || !okB || sa.Dev == sb.Dev
}
