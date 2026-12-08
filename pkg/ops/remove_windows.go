package ops

import (
	"errors"

	"golang.org/x/sys/windows"
)

// transientRemoveError reports a folder that another process holds for a
// moment, such as an antivirus scan or the search indexer.
func transientRemoveError(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_DIR_NOT_EMPTY) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
