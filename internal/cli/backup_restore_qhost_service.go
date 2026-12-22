package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostsecurity"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// qhostRestorer lets the restore of qhost open its vault, check its files with their readers and reach the host service.
type qhostRestorer struct{}

func init() { hostchange.SetQhostRestore(qhostRestorer{}) }

func (qhostRestorer) OpenVault(dir string, in hostchange.RestoreVaultInput) ([]byte, error) {
	return hostvault.Adopt(dir, in.Passphrase, in.RecoveryKey)
}

func (qhostRestorer) CheckState(dir string) error {
	return errors.Join(hostservice.StateRefusals(dir)...)
}

func (qhostRestorer) CheckConfig(root, p string) error {
	full := filepath.Join(root, p)
	var err error
	switch p {
	case areas.FilePath:
		_, err = areas.Read(full)
	case schedule.FilePath:
		_, _, err = schedule.Read(schedule.Paths{File: full, Window: filepath.Join(root, window.HostFilePath)})
	case window.HostFilePath:
		_, _, err = window.ReadHost(full)
	case backup.HostFilePath:
		_, _, err = backup.ReadHostSwitch(full)
	case displayname.FilePath:
		_, err = displayname.Read(full)
	case netshow.StatePath:
		_, err = netshow.Read(full)
	case hostsecurity.File:
		_, _, err = hostsecurity.Read(os.DirFS(root))
	case hostfirewall.ReasonsFile:
		_, _, err = hostfirewall.ReadReasons(os.DirFS(root))
	default:
		return checkProfileFile(root, p)
	}
	return err
}

// checkProfileFile checks the profile of a layer or the record of where it came from.
func checkProfileFile(root, p string) error {
	for _, l := range profile.Layers {
		switch p {
		case filepath.Join(profile.Dir, l.File()):
			data, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				return err
			}
			return profile.Validate(l, data)
		case filepath.Join(profile.Dir, l.OriginFile()):
			_, _, err := profile.ReadOrigin(filepath.Join(root, profile.Dir), l)
			return err
		}
	}
	return errors.New("this version of qhost has no reader for it")
}

func (qhostRestorer) MachineKey() ([]byte, error) {
	key, err := os.ReadFile(machineKeyPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return key, err
}

func (qhostRestorer) SetMachineKey(ctx context.Context, key []byte) error {
	if key == nil {
		if err := removeMachineKeyDropIn(ctx, machineKeyDropIn); err != nil {
			return err
		}
		return removeMachineKey(machineKeyPath)
	}
	if err := storeMachineKey(machineKeyPath, string(key)); err != nil {
		return err
	}
	return storeMachineKeyDropIn(ctx, machineKeyDropIn)
}

func (qhostRestorer) Answers(ctx context.Context) error { return waitForEndpoint(ctx, hostEndpoint()) }

func (qhostRestorer) MoveTimers(ctx context.Context) error {
	s, _, err := schedule.Read(schedulePaths())
	if err != nil {
		return err
	}
	return moveTimers(ctx, s, func(action string, err error) { _ = recordLocalCtx(ctx, action, err) })
}
