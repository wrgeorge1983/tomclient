//go:build windows

package auth

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// lockFile waits for an exclusive lock, which closing the file releases.
func lockFile(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, new(windows.Overlapped))
}

// replaceFile retries for a second, because Windows refuses to replace a file
// while another process is reading it.
func replaceFile(from, to string) error {
	var err error
	for range 100 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

func matchOwner(path, dir string) error {
	return nil
}
