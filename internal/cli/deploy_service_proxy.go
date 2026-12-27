package cli

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/traefikfilter"
)

// proxySyncPause bounds how often a proxy that keeps connecting has its networks looked at.
const proxySyncPause = 5 * time.Second

// serveProxySocket runs the filter through which the proxy reads containers, beside the service: when it fails,
// the service goes on. A proxy that starts to watch may have a container made anew by hand, so its networks are looked
// at each time. The returned function stops it and waits.
func serveProxySocket(ctx context.Context, engineSocket string, exec *compose.Executor, log *slog.Logger) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	watched := make(chan struct{}, 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		err := traefikfilter.Serve(ctx, traefikfilter.Dir, engineSocket, log, func() {
			select {
			case watched <- struct{}{}:
			default:
			}
		})
		if err != nil {
			log.Error("the socket for the proxy is not served; routes from labels are missing", "error", err)
		}
	})
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-watched:
				if err := exec.SyncProxy(ctx, proxyLog{log}); err != nil && ctx.Err() == nil {
					log.Warn("the proxy is not in the network of every stack with Traefik labels", "error", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(proxySyncPause):
			}
		}
	})
	return func() { cancel(); wg.Wait() }
}

// proxyLog writes what a look at the networks of the proxy did to the log of the service.
type proxyLog struct{ log *slog.Logger }

func (l proxyLog) Step(string) {}

func (l proxyLog) Printf(format string, args ...any) {
	l.log.Debug("networks of the proxy", "text", fmt.Sprintf(format, args...))
}
