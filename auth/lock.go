package auth

import (
	"fmt"
	"os"
	"path/filepath"
)

// withTokenLock runs fn while no other goroutine or process holds the lock on
// the stored token. The system releases the lock if the process dies.
func withTokenLock(configDir string, fn func() error) error {
	if configDir == "" {
		configDir = GetConfigDir()
	}
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	lockPath := filepath.Join(configDir, "token.lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("failed to open token lock: %w", err)
	}
	defer lock.Close()

	if err := matchOwner(lockPath, configDir); err != nil {
		return fmt.Errorf("failed to set owner of token lock: %w", err)
	}
	if err := lockFile(lock); err != nil {
		return fmt.Errorf("failed to lock token: %w", err)
	}
	return fn()
}

// writeFileAtomic replaces path in one step, so that a reader finds either the
// old contents or the new.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := matchOwner(tmp.Name(), dir); err != nil {
		return err
	}
	return replaceFile(tmp.Name(), path)
}
