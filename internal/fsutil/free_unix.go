//go:build !windows

package fsutil

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// FreeSpace returns the bytes available to the current user on the volume
// holding dir.
func FreeSpace(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, fmt.Errorf("free space of %q: %w", dir, err)
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}
