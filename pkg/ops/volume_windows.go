package ops

import "os"

// sameVolume cannot tell a mounted folder from its stat on Windows; the
// rename itself refuses one, and the move reports that.
func sameVolume(_, _ os.FileInfo) bool { return true }
