package git

import "io/fs"

// ownedByMe is never asked on Windows, which has no SSH connection reuse.
func ownedByMe(fs.FileInfo) bool { return false }
