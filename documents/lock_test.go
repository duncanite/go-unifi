package documents_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"go.farcloser.world/filesystem/flock"
	"go.farcloser.world/xos"

	"github.com/duncanite/go-unifi/documents"
)

var errOwn = errors.New("the function's own")

// TestLockedMakesTheDirectoryAndItsLock: dump locks a directory that is not
// there yet, and the lock it leaves is no document and not in a dump's way.
func TestLockedMakesTheDirectoryAndItsLock(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "console")
	lock := filepath.Join(dir, documents.LockName)

	ran := false

	if err := documents.Locked(t.Context(), dir, true, func() error {
		ran = true

		return nil
	}); err != nil || !ran {
		t.Fatalf("Locked = %v, ran = %v", err, ran)
	}

	if info, err := xos.Stat(lock); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the lock file: %v, %v", info, err)
	}

	if empty, err := documents.Empty(dir); err != nil || !empty {
		t.Fatalf("Empty = %v, %v: the lock counts as a file", empty, err)
	}

	// A second run finds the lock there and takes it again.
	if err := documents.Locked(t.Context(), dir, false, func() error { return nil }); err != nil {
		t.Fatalf("Locked again = %v", err)
	}
}

// TestLockedExcludesAsItSays: a writer is alone, readers are together, and
// what the function returns is what Locked returns.
func TestLockedExcludesAsItSays(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	lock := filepath.Join(dir, documents.LockName)

	err := documents.Locked(t.Context(), dir, true, func() error {
		if _, held := flock.TryShared(lock); !errors.Is(held, flock.ErrLockWouldBlock) {
			t.Errorf("a reader beside a writer: %v, want ErrLockWouldBlock", held)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = documents.Locked(t.Context(), dir, false, func() error {
		other, shared := flock.TryShared(lock)
		if shared != nil {
			t.Errorf("a reader beside a reader: %v", shared)

			return nil
		}

		if _, alone := flock.TryExclusive(lock); !errors.Is(alone, flock.ErrLockWouldBlock) {
			t.Errorf("a writer beside two readers: %v, want ErrLockWouldBlock", alone)
		}

		return other.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}

	if err = documents.Locked(t.Context(), dir, true, func() error { return errOwn }); !errors.Is(err, errOwn) {
		t.Fatalf("Locked = %v, want the function's error", err)
	}
}

// TestLockedGivesUpWithItsContext: a run that waits on another's lock stops
// waiting when it is told to, and does not run.
func TestLockedGivesUpWithItsContext(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	err := documents.Locked(t.Context(), dir, true, func() error {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		waited := documents.Locked(ctx, dir, true, func() error {
			t.Error("the second run ran beside the first")

			return nil
		})
		if !errors.Is(waited, context.Canceled) {
			t.Errorf("a wait that was cancelled: %v, want context.Canceled", waited)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLockedWritesThroughNoLink: a lock that is a link to nowhere, as a
// checkout can hold one, is not followed to make a file elsewhere. It is no
// lock, and the run is refused without having run.
func TestLockedWritesThroughNoLink(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")

	if err := os.Symlink(elsewhere, filepath.Join(dir, documents.LockName)); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}

	for _, exclusive := range []bool{true, false} {
		err := documents.Locked(t.Context(), dir, exclusive, func() error {
			t.Error("ran under a lock that is a link to nowhere")

			return nil
		})
		if !errors.Is(err, flock.ErrLockFail) {
			t.Fatalf("exclusive %v: Locked = %v, want ErrLockFail", exclusive, err)
		}

		if _, err = xos.Stat(elsewhere); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("exclusive %v: the link's target was made: %v", exclusive, err)
		}
	}
}
