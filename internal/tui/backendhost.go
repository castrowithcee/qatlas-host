package tui

import "context"

type hostKey struct{}

// WithHost returns ctx that makes a routing Backend send the channel and proposal calls to the host service, which
// keeps the notification channels of the host. No deploy service sees such a call.
func WithHost(ctx context.Context) context.Context { return context.WithValue(ctx, hostKey{}, true) }

// HostOf reports whether WithHost marked ctx.
func HostOf(ctx context.Context) bool { v, _ := ctx.Value(hostKey{}).(bool); return v }
