package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (f *fakeBackend) NotifySet(ctx context.Context, args control.NotifySetArgs) (control.NotifyChannelInfo, error) {
	if err := f.actCtx(ctx, "notifyset", args.Name); err != nil {
		return control.NotifyChannelInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets = append(f.sets, args)
	for i, c := range f.notify {
		if c.Name != args.Name {
			continue
		}
		if len(args.Events) > 0 {
			c.Events = args.Events
		}
		if args.DigestWait != nil {
			c.DigestWait = *args.DigestWait
		}
		if len(args.ImmediateEvents) > 0 {
			c.ImmediateEvents = args.ImmediateEvents
		}
		f.notify[i] = c
		return c, nil
	}
	return control.NotifyChannelInfo{}, control.NewError(control.CodeNotFound, "no such channel")
}

func (f *fakeBackend) NotifyFollow(ctx context.Context) (control.NotifyFollowInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.followErr != nil {
		return control.NotifyFollowInfo{}, f.followErr
	}
	return control.NotifyFollowInfo{FollowHost: f.followBy[callTarget(ctx)]}, nil
}

func (f *fakeBackend) NotifyFollowSet(ctx context.Context, follow bool) (control.NotifyFollowInfo, error) {
	if err := f.actCtx(ctx, "notifyfollow", map[bool]string{true: "on", false: "off"}[follow]); err != nil {
		return control.NotifyFollowInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.followBy == nil {
		f.followBy = map[string]bool{}
	}
	f.followBy[callTarget(ctx)] = follow
	return control.NotifyFollowInfo{FollowHost: follow}, nil
}
