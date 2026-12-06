package hostservice

import (
	"context"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"

	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// measureInterval is the one beat of the central measurement; a stream with a longer interval takes every
// n-th measurement.
const measureInterval = 2 * time.Second

// sampler measures network and GPUs; *hostmetrics.Sampler satisfies it. Its rates refer to its previous call.
type sampler interface {
	Sample(context.Context) (hostmetrics.Snapshot, error)
}

// newKitSampler returns a fresh sampler, or nil where the platform has no source.
func newKitSampler() sampler {
	s, err := hostmetrics.New(hostmetrics.Options{})
	if err != nil {
		return nil
	}
	return s
}

// measureUsage reads the load of the host and adds network and GPUs from sp, which may be nil.
func (s *server) measureUsage(ctx context.Context, sp sampler) (usage.Usage, error) {
	u, err := s.usageSource.Read(ctx)
	if err != nil {
		return usage.Usage{}, err
	}
	if sp != nil {
		if snap, err := sp.Sample(ctx); err == nil {
			u.SetMetrics(snap)
		}
	}
	return u, nil
}

// usageResult is one beat of the hub: a measurement, or the error of a failed one, and the number of the beat
// in the current run.
type usageResult struct {
	u    usage.Usage
	err  error
	beat int
}

// usageHub measures the load once per beat for all open streams. It runs only while a stream is subscribed,
// and in a goroutine of its own, so a slow measurement (GPU) holds no stream and no other request.
type usageHub struct {
	s *server

	mu     sync.Mutex
	subs   map[chan usageResult]struct{}
	last   *usageResult // the latest measurement of the current run, for a stream that joins later
	cancel context.CancelFunc
}

// subscribe returns a channel with the measurements, newest only, and the function that ends the subscription.
// The first subscriber starts the measurement; the last one to leave stops it.
func (h *usageHub) subscribe() (<-chan usageResult, func()) {
	ch := make(chan usageResult, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		h.subs = map[chan usageResult]struct{}{}
	}
	h.subs[ch] = struct{}{}
	if h.last != nil {
		ch <- *h.last
	}
	if len(h.subs) == 1 {
		ctx, cancel := context.WithCancel(context.Background())
		h.cancel = cancel
		go h.run(ctx)
	}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subs, ch)
		if len(h.subs) == 0 {
			h.cancel()
			h.last = nil
		}
	}
}

func (h *usageHub) run(ctx context.Context) {
	// A new sampler per run, so the first rate does not span a pause without streams.
	sp := h.s.newSampler()
	ticks, stop := h.s.ticker(measureInterval)
	defer stop()
	for beat := 1; ; beat++ {
		u, err := h.s.measureUsage(ctx, sp)
		if ctx.Err() != nil {
			return
		}
		// A failed measurement goes to the streams like a good one and ends them; the run goes on for the next.
		h.publish(ctx, usageResult{u, err, beat})
		select {
		case <-ctx.Done():
			return
		case <-ticks:
		}
	}
}

// publish hands r to every subscriber, replacing a measurement it has not taken yet. A run that was stopped
// publishes nothing, also when a new run has started.
func (h *usageHub) publish(ctx context.Context, r usageResult) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	if r.err == nil {
		h.last = &r
	}
	for ch := range h.subs {
		select {
		case <-ch:
		default:
		}
		ch <- r
	}
}
