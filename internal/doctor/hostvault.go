package doctor

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
)

const vaultTitle = "vault of the host service"

// registerHostVault checks the vault of the host service, which the service itself reports, and the folder and
// file of the machine key, which only root reads.
func registerHostVault(reg *kit.Registry, env Env) error {
	vaultCheck := kit.Check{ID: "host-vault", Title: vaultTitle, Area: areaHost, Run: env.vaultStatus}
	keyCheck := kit.Check{ID: "host-vault-key", Title: "machine key of the vault", Area: areaHost, NeedsRoot: true}
	keyCheck.Run = func(ctx context.Context) ([]kit.Finding, error) {
		return syscheck.NewPaths(keyCheck, env.paths(env.machineKeySpecs()...)).Run(ctx)
	}
	return register(reg, vaultCheck, keyCheck)
}

// vaultStatus asks the host service, as an administrator may: a locked vault is a warning with the way to open it,
// credentials without a vault are an info.
func (e Env) vaultStatus(ctx context.Context) ([]kit.Finding, error) {
	if e.Ask == nil {
		return unchecked(vaultTitle, NoServiceReason), nil
	}
	var res control.VaultStatusResult
	reason, err := e.ask(ctx, TargetHost, control.VaultStatusCommand, &res)
	switch {
	case err != nil:
		return nil, err
	case reason != "":
		return unchecked(vaultTitle, reason), nil
	}
	switch {
	case res.State == control.VaultLocked:
		return []kit.Finding{{ID: "host-vault.locked", Severity: kit.SeverityWarning, Subject: vaultTitle,
			Cause:    "the vault is locked (" + lockedWhy(res) + "), so the functions that need the credentials of the host fail, such as the host's notification channels",
			NextStep: "Open it at a terminal with 'qhost vault unlock' or in 'qhost tui' under Settings, Host channels." + lockedStep(res)}}, nil
	case res.State == control.VaultNone && res.Plain > 0:
		return []kit.Finding{{ID: "host-vault.plain", Severity: kit.SeverityInfo, Subject: vaultTitle,
			Cause:    "the credentials of the host service lie without a vault, readable by the host service only",
			NextStep: "Encrypt them with 'sudo qhost vault setup' or in 'qhost tui' under Settings, Host channels."}}, nil
	}
	return nil, nil
}

func lockedWhy(res control.VaultStatusResult) string {
	switch res.Reason {
	case control.VaultReasonStrict:
		return "it opens only by a person"
	case control.VaultReasonNoMachineKey:
		return "systemd passed no machine key"
	case control.VaultReasonWrongMachineKey:
		return "the machine key systemd passed does not open it"
	case control.VaultReasonFailed:
		return "it could not be read, the log of the host service tells why"
	}
	return "reason unknown"
}

// lockedStep adds what makes a vault that should open itself do so.
func lockedStep(res control.VaultStatusResult) string {
	switch res.Reason {
	case control.VaultReasonNoMachineKey, control.VaultReasonWrongMachineKey:
		return " To make a new machine key, run 'sudo qhost vault strict off' once it is open."
	}
	return ""
}

// machineKeySpecs lists the folder and the file of the machine key that exist, so a host without them has no
// finding. Both are root's alone: the service reads the key only from systemd.
func (e Env) machineKeySpecs() []syscheck.PathSpec {
	var specs []syscheck.PathSpec
	dir, key := path.Dir(hostvault.MachineKeyPath), hostvault.MachineKeyPath
	if _, err := os.Lstat(filepath.Join(e.Root, dir)); err == nil {
		specs = append(specs, syscheck.PathSpec{ID: "dir", Path: dir, Dir: true, Owner: "root", Mode: fs.ModeDir | 0o700})
	}
	if _, err := os.Lstat(filepath.Join(e.Root, key)); err == nil {
		specs = append(specs, syscheck.PathSpec{ID: "file", Path: key, Owner: "root", Mode: 0o600})
	}
	return specs
}
