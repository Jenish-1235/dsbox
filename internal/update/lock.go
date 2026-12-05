package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Jenish-1235/dsbox/internal/layout"
	"github.com/Jenish-1235/dsbox/internal/ui"
)

// heldEnv tells a ds that its parent holds the lock already: the ds apply
// that ds update runs with the new binary.
const heldEnv = "DS_LOCK_HELD"

// Lock takes the devbox's one lock for changing what ds installed. ds update,
// ds rollback and ds apply hold it while they run, so two never write ds.json
// and the components' files at once; a second one waits for the first. The
// lock goes with the process however it ends. release lets it go sooner.
func Lock(l layout.Layout, out ui.Printer) (release func(), err error) {
	if os.Getenv(heldEnv) == "1" {
		return func() {}, nil
	}
	if err := os.MkdirAll(l.StateDir(), 0o755); err != nil {
		return nil, fmt.Errorf("create state folder: %w", err)
	}
	path := filepath.Join(l.StateDir(), "ds.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	fd := int(f.Fd())
	err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		out.Text("Waiting for another ds update or ds apply to finish")
		err = syscall.Flock(fd, syscall.LOCK_EX)
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	os.Setenv(heldEnv, "1")
	return func() {
		os.Unsetenv(heldEnv)
		syscall.Flock(fd, syscall.LOCK_UN)
		f.Close()
	}, nil
}
