//go:build !windows

package auth

import (
	"errors"
	"os"
	"syscall"
)

// lockFile waits for an exclusive lock, which closing the file releases.
func lockFile(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

func replaceFile(from, to string) error {
	return os.Rename(from, to)
}

// matchOwner gives path the owner of dir when running as root. Under sudo the
// config directory is the original user's, who must still be able to read it.
func matchOwner(path, dir string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return os.Chown(path, int(owner.Uid), int(owner.Gid))
}
