// Package fsutil holds the small file-system helpers the rest of the app
// relies on: checking that the output folder is usable, and (later) safe file
// names and collision-free moves into it.
package fsutil

import (
	"errors"
	"fmt"
	"os"
)

// CheckWritableDir returns nil only if dir exists, is a directory, and a file
// can actually be created in it. It never creates dir: a missing output folder
// is reported to the user instead of being silently made somewhere unexpected.
func CheckWritableDir(dir string) error {
	st, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("output folder %q does not exist", dir)
	}
	if err != nil {
		return fmt.Errorf("output folder %q: %w", dir, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("output folder %q is not a directory", dir)
	}

	// Permission bits are unreliable on Windows, so probe with a real write.
	f, err := os.CreateTemp(dir, ".dropanything-probe-*")
	if err != nil {
		return fmt.Errorf("output folder %q is not writable: %w", dir, err)
	}
	name := f.Name()
	closeErr := f.Close()
	removeErr := os.Remove(name)
	if err := errors.Join(closeErr, removeErr); err != nil {
		return fmt.Errorf("output folder %q: cleaning up probe file: %w", dir, err)
	}
	return nil
}
