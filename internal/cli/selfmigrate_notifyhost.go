package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

const notifyHostName = "notify-host-channels"

// notifyHostTransition makes the channels of the system deploy service the channels of the host, where the host has
// none yet, and lets the system deploy service follow them. The host service of the earlier release still runs and
// is the only writer of its channels, so the step only hands them over in notifier.HostImportFile, which that
// service does not know; the host service of this release takes them at its start, before it picks up any event of
// an instance, and the update restarts it before the deploy service. The files of the deploy service stay as they
// are and only notifier.FollowFile is added, so the earlier release, which does not know it, sends through them
// again after a way back, and the update record of the instance keeps deciding which notice is new. Without the
// deploy service, its channels or the state of the host service, and where the host has channels, nothing changes.
// Credentials go from store to file and never into the report or an error.
var notifyHostTransition = transition{
	name: notifyHostName,
	done: func(_ context.Context, root string) (bool, error) {
		list, err := notifyHostPending(root)
		return len(list) == 0, err
	},
	apply: func(ctx context.Context, root string) error {
		list, err := notifyHostPending(root)
		if err != nil || len(list) == 0 {
			return err
		}
		deployDir := filepath.Join(root, service.DefaultStateDir)
		imp := notifier.HostImport{Channels: list, Credentials: map[string]string{}}
		for _, c := range list {
			for _, name := range []string{notifier.SecretName(c.Name), notifier.KeyName(c.Name)} {
				v, err := credentials.ReadValue(deployDir, name)
				switch {
				case errors.Is(err, credentials.ErrNotFound):
				case err != nil:
					return fmt.Errorf("read the credentials of the channel %s: %w", c.Name, err)
				default:
					imp.Credentials[name] = v
				}
			}
		}
		if err := notifier.WriteHostImport(filepath.Join(root, hostservice.DefaultStateDir), imp); err != nil {
			return fmt.Errorf("hand the channels to the host service: %w", err)
		}
		follow, err := notifier.OpenFollow(deployDir)
		if err == nil {
			err = follow.Set(true)
		}
		if err != nil {
			return fmt.Errorf("let the system deploy service follow the channels of the host: %w", err)
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: handed %d channels of the system deploy service to the host service, "+
			"which takes them at its start; the system deploy service follows the channels of the host\n", notifyHostName, len(list))
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) {
		return []string{service.DefaultStateDir + "/" + notifier.FollowFile, hostservice.DefaultStateDir + "/" + notifier.HostImportFile}, nil
	},
}

// notifyHostPending returns the channels of the system deploy service the step still hands to the host; none when
// the step has nothing to do.
func notifyHostPending(root string) ([]notifier.Channel, error) {
	deployDir := filepath.Join(root, service.DefaultStateDir)
	if !deploysetup.Installed(root) {
		return nil, nil
	}
	if _, err := os.Lstat(filepath.Join(deployDir, notifier.FollowFile)); !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	hostDir := filepath.Join(root, hostservice.DefaultStateDir)
	info, err := os.Lstat(hostDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case !info.IsDir():
		return nil, fmt.Errorf("the state of the host service %s is not a folder", hostDir)
	}
	own, err := notifier.OpenSettings(deployDir)
	if err != nil {
		return nil, err
	}
	list, err := own.List()
	if err != nil || len(list) == 0 {
		return nil, err
	}
	host, err := notifier.OpenHostSettings(hostDir)
	if err != nil {
		return nil, err
	}
	if have, err := host.List(); err != nil || len(have) > 0 {
		return nil, err
	}
	return list, nil
}
