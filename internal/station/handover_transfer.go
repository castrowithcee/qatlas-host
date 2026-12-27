package station

import (
	"errors"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// transfers are the transfers of this station, by handover.key. Each ends with the station, and nothing of it is kept but
// why it failed, until the next one of the same handover.
type transfers struct {
	mu  sync.Mutex
	all map[string]*running
}

// running is one transfer.
type running struct {
	cancel func()
	done   chan struct{}

	mu  sync.Mutex
	now control.ControlHandover
	err error
	// refused is the code with which the host refusedBy ended the transfer, empty for every other end.
	refused, refusedBy string
}

func (t *transfers) get(key string) *running {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.all[key]
}

// stop ends the transfer key and waits for its end.
func (t *transfers) stop(key string) {
	t.mu.Lock()
	r := t.all[key]
	delete(t.all, key)
	t.mu.Unlock()
	if r != nil {
		r.cancel()
		<-r.done
	}
}

func (r *running) ended() bool {
	select {
	case <-r.done:
		return true
	default:
		return false
	}
}

func (r *running) stand() control.ControlHandover {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.now
}

// transfer starts the transfer v needs, or joins the one that runs, and returns at once.
func (h *handover) transfer(v view) control.ControlHandover {
	t := &h.s.transfers
	t.mu.Lock()
	defer t.mu.Unlock()
	if r := t.all[h.key()]; r != nil && !r.ended() {
		return r.stand()
	}
	if t.all == nil {
		t.all = map[string]*running{}
	}
	v.Next, v.Transferring = control.HandoverNextWait, true
	r := &running{done: make(chan struct{}), now: v.ControlHandover}
	t.all[h.key()] = r
	h.log("transfer", nil)
	r.cancel = h.s.Hosts.TransferHandover(stationquery.HandoverTransfer{ID: h.args.ID,
		Source: stationquery.HandoverEnd{Pairing: h.source, Engine: h.args.SourceEngine},
		Target: stationquery.HandoverEnd{Pairing: h.target, Engine: h.args.TargetEngine},
		Progress: func(received, size int64, waiting bool) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.now.Received, r.now.Size, r.now.Waiting = received, max(size, r.now.Size), waiting
		}}, func(err error) { h.transferred(r, err) })
	return v.ControlHandover
}

// transferred ends r with err.
func (h *handover) transferred(r *running, err error) {
	var e *stationquery.TransferError
	refused, by := "", ""
	if errors.As(err, &e) {
		refused, by = refusedWith(e.Err), e.Side
		err = h.wording(e.Side, e.Err, "a piece of the archive")
	}
	h.log("transfer ended", err)
	if t := &h.s.transfers; err == nil {
		t.mu.Lock()
		if t.all[h.key()] == r {
			delete(t.all, h.key())
		}
		t.mu.Unlock()
	}
	r.mu.Lock()
	r.err, r.refused, r.refusedBy = err, refused, by
	r.mu.Unlock()
	close(r.done)
	h.s.wakeMoves()
}

// broughtBack adds to v why the last transfer failed, as long as the archive is still to be transferred.
func (h *handover) broughtBack(v *view) {
	r := h.s.transfers.get(h.key())
	if r == nil || !r.ended() || v.Next != control.HandoverNextTransfer {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	v.fail(r.err)
}
