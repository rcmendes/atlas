package runjournal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// WithLock runs fn while holding the machine-wide lock called name on the Workspace in wsDir, so one
// writer at a time changes what the lock guards. Writers in other processes wait for it too, and the lock
// is released if the holder dies. The lock file sits beside the Workspace's Run journals, never in the Map.
func WithLock(wsDir, name string, fn func() error) (err error) {
	path, err := Path(wsDir, name)
	if err != nil {
		return err
	}
	path = strings.TrimSuffix(path, ".json") + ".lock"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close lock file: %w", cerr))
		}
	}()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	return fn()
}
