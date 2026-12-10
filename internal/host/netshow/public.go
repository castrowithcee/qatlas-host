package netshow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// Fetcher gets the body of an https address; tests replace it so no request leaves the machine.
type Fetcher func(ctx context.Context, url string) ([]byte, error)

const (
	fetchTimeout = 5 * time.Second
	maxAnswer    = 128
)

// HTTPFetcher asks the service for real. It sends no cookie, no account and only the name "qhost" as user agent, and it
// follows no redirect, so the answer comes from the service the admin chose.
func HTTPFetcher() Fetcher {
	client := &http.Client{Timeout: fetchTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, url string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "qhost")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("the service answered %s", resp.Status)
		}
		return io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	}
}

// PublicAddress asks the service for the public address of this host and checks that the answer is one.
func PublicAddress(ctx context.Context, fetch Fetcher, url string) (netip.Addr, error) {
	body, err := fetch(ctx, url)
	if err != nil {
		return netip.Addr{}, err
	}
	a, err := netip.ParseAddr(strings.TrimSpace(string(body)))
	if err != nil {
		return netip.Addr{}, errors.New("the service did not answer an IP address")
	}
	return a.Unmap(), nil
}
