package station

import (
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// hostsAtOnce bounds the hosts asked at the same time.
const hostsAtOnce = 8

// atOnce calls ask for every pairing of list with its index, hostsAtOnce at a time, and waits for all of them.
func atOnce(list []pairings.Pairing, ask func(i int, p pairings.Pairing)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, hostsAtOnce)
	for i, p := range list {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			ask(i, p)
		})
	}
	wg.Wait()
}

// inGroup returns the pairings of the group, the empty name being the hosts without one.
func inGroup(list []pairings.Pairing, group string) ([]pairings.Pairing, error) {
	list = slices.DeleteFunc(list, func(p pairings.Pairing) bool { return p.Group != group })
	if len(list) == 0 {
		return nil, control.NewError(control.CodeNoSuchGroup, pairings.ErrNoGroup.Error())
	}
	return list, nil
}
