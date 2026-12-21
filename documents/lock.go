package documents

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mycophonic/primordium/fault"
	"github.com/mycophonic/primordium/filesystem"
	"go.farcloser.world/filesystem/flock"
	"go.farcloser.world/xos"
)

// LockName is the lock file of a documents directory: a dotfile, which is
// neither a document nor in the way of a dump. It is made once and stays,
// since removing a lock file retires the lock under whoever holds it. A
// repository that keeps the directory commits it, so that a checkout has it
// and a run that only reads writes nothing.
const LockName = ".lock"

// Locked runs function holding the documents directory's advisory lock:
// exclusive for a command that writes the files or the console, shared for
// one that only reads, so two plans run together and a plan waits for an
// apply. Two applies at once would plan from the same snapshot and both
// create the same documents; in turn, the second finds the first's work
// and does nothing. The lock is this host's: it orders the invocations on
// one checkout. The lock is a file in the directory, so Locked creates both
// when they are missing: dump takes it before the first document exists.
// The wait for the lock ends with ctx.
func Locked(ctx context.Context, dir string, exclusive bool, function func() error) error {
	// #nosec G301 -- a directory of the repository's working tree, made as git makes them; a document holds no secret.
	if err := os.MkdirAll(dir, filesystem.DirPermissionsDefault); err != nil {
		return fmt.Errorf("%w: creating %s: %w", fault.ErrWriteFailure, dir, err)
	}

	path := filepath.Join(dir, LockName)

	if err := makeLock(path); err != nil {
		return fmt.Errorf("%w: creating %s: %w", fault.ErrWriteFailure, path, err)
	}

	with := flock.WithShared
	if exclusive {
		with = flock.WithExclusive
	}

	err := with(ctx, path, function)
	if errors.Is(err, flock.ErrLockFail) || errors.Is(err, flock.ErrLockWouldBlock) {
		return fmt.Errorf("locking %s: %w", dir, err)
	}

	return err
}

// makeLock makes the lock file when there is none. O_EXCL makes this the
// call that creates it or creates nothing: a name that is already there, a
// link to nowhere included, is left as it is, and never written through.
// What is there is then flock's to take or to refuse.
func makeLock(path string) error {
	file, err := xos.OpenFile(path, os.O_RDONLY|os.O_CREATE|os.O_EXCL, filesystem.FilePermissionsDefault)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}

	if err != nil {
		return err //nolint:wrapcheck // wrapped by Locked, the only caller
	}

	return file.Close() //nolint:wrapcheck // wrapped by Locked, the only caller
}
