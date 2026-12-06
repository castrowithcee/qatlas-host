package hostservice

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// maxStreams bounds the streams open at once, so some of the maxConns connections stay free for other requests.
const maxStreams = 4

// usageStream is a started stream of the load of the host; it holds one of the maxStreams slots.
type usageStream struct {
	// every is the n of "every n-th beat", next the beat due next; values and leave belong to the subscription
	// at the hub.
	every  int
	next   int
	values <-chan usageResult
	leave  func()
}

func realTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}

// readUsage measures on its own, without the hub: a fresh sampler is primed, so the network rate of an
// answer is the traffic during the CPU measurement of about 200 ms.
func (s *server) readUsage(ctx context.Context, _ json.RawMessage) (any, error) {
	sp := s.newSampler()
	if sp != nil {
		_, _ = sp.Sample(ctx)
	}
	return s.measureUsage(ctx, sp)
}

// firstWait bounds the wait for the first measurement of a stream.
const firstWait = 10 * time.Second

// startUsageStream takes a slot for a stream, subscribes it to the central measurement and returns the first
// measurement as its answer. A stream with an interval that is no multiple of the beat gets the next longer one. The caller serves the rest of the
// stream and frees the slot.
func (s *server) startUsageStream(c *call) (any, error) {
	var a control.HostUsageStreamArgs
	if len(c.args) > 0 && proposals.DecodeStrict(c.args, &a) != nil {
		return nil, badRequest()
	}
	seconds := cmp.Or(a.IntervalSeconds, control.HostUsageStreamDefaultSeconds)
	if seconds < control.HostUsageStreamMinSeconds || seconds > control.HostUsageStreamMaxSeconds {
		return nil, control.NewError(control.CodeInvalid, fmt.Sprintf("the interval must be %d to %d seconds",
			control.HostUsageStreamMinSeconds, control.HostUsageStreamMaxSeconds))
	}
	s.mu.Lock()
	full := s.streams >= maxStreams
	if !full {
		s.streams++
	}
	s.mu.Unlock()
	if full {
		return nil, control.NewError(control.CodeBusy, fmt.Sprintf("%d usage streams are open, the most the service serves at once", maxStreams))
	}
	values, leave := s.hub.subscribe()
	c.stream = &usageStream{every: (seconds*int(time.Second) + int(measureInterval) - 1) / int(measureInterval), values: values, leave: leave}
	select {
	case r := <-values:
		c.stream.next = r.beat + c.stream.every
		return r.u, r.err
	case <-time.After(firstWait):
		return nil, control.NewError(control.CodeInternal, "the first measurement did not arrive")
	}
}

// streamUsage sends first and then the measurement of every every-th beat of the hub. It ends silently when the
// peer closes the connection or a write fails, and with an error when the service stops or the peer is no
// administrator any more. The one log entry of the stream is written already; it frees the slot of the stream.
func (s *server) streamUsage(ctx context.Context, conn net.Conn, br *bufio.Reader, uid uint32, st *usageStream, first control.Response) {
	s.mu.Lock()
	s.conns[conn] = true
	s.mu.Unlock()
	defer func() {
		st.leave()
		s.mu.Lock()
		s.streams--
		s.mu.Unlock()
	}()
	if !s.respond(conn, first) || !first.OK {
		return
	}
	// The peer sends nothing after its request, so a read returns only when it closes or breaks the protocol;
	// either ends the stream at once instead of at a write up to an interval later. The read ends when handle
	// closes the connection.
	gone := make(chan struct{})
	_ = conn.SetReadDeadline(time.Time{})
	go func() {
		defer close(gone)
		_, _ = br.ReadByte()
	}()
	for {
		var r usageResult
		select {
		case <-ctx.Done():
		case <-gone:
		case r = <-st.values:
			// Counted in beats, not in values taken: the hub replaces a value the stream did not take in time, and a
			// count of values would then skip the due send.
			if r.err == nil && r.beat < st.next {
				continue
			}
			st.next = r.beat + st.every
		}
		var resp control.Response
		select {
		case <-ctx.Done():
			resp = failure(control.NewError(control.CodeStopping, "the service stops"))
		case <-gone:
			return
		default:
			if !s.admitted(uid) {
				resp = failure(control.ErrNotAdmin())
			} else {
				resp = s.run(control.Command{Handle: func(context.Context, json.RawMessage) (any, error) { return r.u, r.err }}, &call{uid: uid})
			}
		}
		if !s.respond(conn, resp) || !resp.OK {
			return
		}
	}
}
