package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (f *fakeBackend) RepoProbeChanged(ctx context.Context, url string) (control.RepoProbeResult, error) {
	if err := f.actCtx(ctx, "probechanged", url); err != nil {
		return control.RepoProbeResult{}, err
	}
	return f.probe, nil
}

func (f *fakeBackend) RepoRekey(ctx context.Context, args control.RepoRekeyArgs) (control.RepoRekeyResult, error) {
	if err := f.actCtx(ctx, "rekey", args.URL); err != nil {
		return control.RepoRekeyResult{}, err
	}
	f.mu.Lock()
	f.rekeys = append(f.rekeys, args)
	f.mu.Unlock()
	return control.RepoRekeyResult{Host: "git.example.test", Port: "22", From: args.From, To: args.To, Backup: "known_hosts.bak-1"}, nil
}
