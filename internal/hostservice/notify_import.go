package hostservice

import (
	"errors"
	"io/fs"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// importChannels takes the channels the update handed over in notifier.HostImportFile into the files of the host,
// once and only while the host has none, and removes the file. The credentials go first, so an interrupted import
// leaves the file to be taken again at the next start. A file that cannot be used stays for the next start.
func (n *hostNotify) importChannels(stateDir string) {
	imp, err := notifier.ReadHostImport(stateDir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		n.log.Error("the channels the update handed over cannot be read; the file stays", "file", notifier.HostImportFile, "error", err)
		return
	}
	list, err := n.settings.List()
	if err != nil {
		n.log.Error("the channels the update handed over are not taken: the channels of the host cannot be read", "error", err)
		return
	}
	if len(list) == 0 {
		if !n.takeImport(imp) {
			return
		}
		n.log.Info("the channels the update handed over are now channels of the host", "channels", len(imp.Channels))
	} else {
		n.log.Warn("the channels the update handed over are not taken: the host has channels already")
	}
	if err := notifier.RemoveHostImport(stateDir); err != nil {
		n.log.Error("the file of the channels the update handed over cannot be removed", "error", err)
	}
}

// takeImport stores the credentials and then the channels of imp and tells whether all of it was stored.
func (n *hostNotify) takeImport(imp notifier.HostImport) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, name := range slices.Sorted(maps.Keys(imp.Credentials)) {
		if err := n.creds.Set(name, imp.Credentials[name]); err != nil {
			n.log.Error("a credential the update handed over cannot be stored; the file stays", "credential", name, "error", err)
			return false
		}
	}
	if err := n.settings.Import(imp.Channels); err != nil {
		n.log.Error("the channels the update handed over cannot be stored; the file stays", "error", err)
		return false
	}
	return true
}
