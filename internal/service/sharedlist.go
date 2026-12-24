package service

import (
	"context"
	"sync"

	"github.com/castrowithcee/qatlas-kit/docker"
)

// sharedList is the engine with one list of the containers for everyone who asks: the list takes one request per
// container of the host, and the readiness checks of all stacks ask for it at once.
type sharedList struct {
	Docker
	once sync.Once
	all  []docker.Container
	err  error
}

func (s *sharedList) List(ctx context.Context) ([]docker.Container, error) {
	s.once.Do(func() {
		lctx, cancel := context.WithTimeout(ctx, monitorListTimeout)
		defer cancel()
		s.all, s.err = s.Docker.List(lctx)
	})
	return s.all, s.err
}
