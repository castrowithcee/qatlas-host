package tui

import (
	"context"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The stores a fakeBackend and its host service answer live beside it, as the host backup switch does: host is what
// the host service answers, by what each deploy service answers; a service in errs answers with that error.
type fakeStorage struct {
	host   control.StorageResult
	by     map[string]control.StorageResult
	errs   map[string]error
	hostOK bool
}

var (
	storageMu sync.Mutex
	storages  = map[*fakeBackend]fakeStorage{}
)

func (f *fakeBackend) setStorage(s fakeStorage) {
	storageMu.Lock()
	defer storageMu.Unlock()
	s.hostOK = true
	storages[f] = s
}

func (f *fakeBackend) storage(service string) (control.StorageResult, error) {
	storageMu.Lock()
	defer storageMu.Unlock()
	s := storages[f]
	if err := s.errs[service]; err != nil {
		return control.StorageResult{}, err
	}
	if service == storageHostService {
		return s.host, nil
	}
	return s.by[service], nil
}

func (f *fakeBackend) Storage(ctx context.Context) (control.StorageResult, error) {
	return f.storage(EngineOf(ctx))
}

type fakeHostStorage struct{ f *fakeBackend }

func (h fakeHostStorage) Storage(context.Context) (control.StorageResult, error) {
	return h.f.storage(storageHostService)
}

// hostStorageOf is the host service of a test model: only a backend that was given stores has one.
func hostStorageOf(b Backend) HostStorage {
	f, ok := b.(*fakeBackend)
	if !ok {
		return nil
	}
	storageMu.Lock()
	defer storageMu.Unlock()
	if !storages[f].hostOK {
		return nil
	}
	return fakeHostStorage{f}
}
