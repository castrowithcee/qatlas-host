package ownstation

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-kit/filelock"
)

// lockFile is held over the steps of a pairing and of a swap, apart from the lock of the vault, which each step takes.
const lockFile = "station.lock"

// folderLock lets one process at a time, and one goroutine in it, change the keys together with the pairings. A
// sync.Locker cannot fail, so while it is held without the lock of the file, failure stops every access to the vault.
type folderLock struct {
	path string
	mu   sync.Mutex
	file *os.File
	err  atomic.Pointer[error]
}

// Lock implements sync.Locker. It waits until no other process holds the lock.
func (l *folderLock) Lock() {
	l.mu.Lock()
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_RDWR, 0o600)
	if err == nil {
		if err = filelock.Lock(f); err != nil {
			_ = f.Close()
		}
	}
	if err != nil {
		err = fmt.Errorf("the control station cannot be locked against other processes: %v", err)
		l.err.Store(&err)
		return
	}
	l.file = f
}

// Unlock implements sync.Locker.
func (l *folderLock) Unlock() {
	if l.file != nil {
		_ = filelock.Unlock(l.file)
		_ = l.file.Close()
		l.file = nil
	}
	l.err.Store(nil)
	l.mu.Unlock()
}

func (l *folderLock) failure() error {
	if err := l.err.Load(); err != nil {
		return *err
	}
	return nil
}
