package notifier

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

const (
	// HostImportFile hands channels with their credentials to the host service once. The update writes it as root
	// into the state directory of the host service, owned by the owner of that directory; the host service takes
	// the channels into its own files at its next start and removes it. An earlier host service does not know it,
	// so the host service stays the only writer of its channels.
	HostImportFile = "notify-import.json"
	// hostImportSchema is the format number of notify-import.json.
	hostImportSchema = 1
	hostImportMax    = 1 << 20
	hostImportTemp   = ".notify-import-*"
)

// HostImport is the content of HostImportFile. Credentials maps SecretName and KeyName of the channels to their
// values, which never leave the file but into a credential store.
type HostImport struct {
	Channels    []Channel         `json:"channels"`
	Credentials map[string]string `json:"credentials"`
}

type hostImportDoc struct {
	Schema int `json:"schema"`
	HostImport
}

// check refuses channels that are not valid and credentials of no listed channel.
func (imp HostImport) check() error {
	if err := validChannelsFor(imp.Channels, HostEvents); err != nil {
		return err
	}
	for name := range imp.Credentials {
		if !slices.ContainsFunc(imp.Channels, func(c Channel) bool { return name == SecretName(c.Name) || name == KeyName(c.Name) }) {
			return errors.New("a credential of no channel")
		}
	}
	return nil
}

// WriteHostImport writes imp as HostImportFile into stateDir, owned by the owner and group of stateDir with mode
// 0600, replacing an earlier one. No link is followed.
func WriteHostImport(stateDir string, imp HostImport) error {
	if err := imp.check(); err != nil {
		return err
	}
	data, err := json.Marshal(hostImportDoc{Schema: hostImportSchema, HostImport: imp})
	if err != nil {
		return err
	}
	info, err := os.Lstat(stateDir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() {
		return fmt.Errorf("%s is not a folder", stateDir)
	}
	d, err := nofollow.Open(stateDir, "")
	if err != nil {
		return err
	}
	defer d.Close()
	f, err := d.CreateTemp(hostImportTemp, 0o600)
	if err != nil {
		return err
	}
	tmp := filepath.Base(f.Name())
	err = errors.Join(f.Chown(int(st.Uid), int(st.Gid)), f.Chmod(0o600))
	if err == nil {
		_, err = f.Write(data)
	}
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = d.Rename(tmp, HostImportFile)
	}
	if err != nil {
		_ = d.Remove(tmp)
		return err
	}
	return d.Sync()
}

// ReadHostImport reads HostImportFile in stateDir; fs.ErrNotExist when there is none. A file of another format
// or without a number is refused with a *formatnum.Error and left as it is.
func ReadHostImport(stateDir string) (HostImport, error) {
	d, err := nofollow.Open(stateDir, "")
	if err != nil {
		return HostImport{}, err
	}
	defer d.Close()
	f, err := d.OpenFile(HostImportFile, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return HostImport{}, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return HostImport{}, errors.New("the handed over channels are not in a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, hostImportMax+1))
	if err != nil {
		return HostImport{}, err
	}
	if len(data) > hostImportMax {
		return HostImport{}, errors.New("the handed over channels are too large")
	}
	path := f.Name()
	if err := formatnum.CheckJSON(path, "schema", data, hostImportSchema); err != nil {
		return HostImport{}, err
	}
	var doc hostImportDoc
	if err := strictDecode(data, &doc); err != nil {
		return HostImport{}, errors.New("the handed over channels are not valid")
	}
	if err := doc.check(); err != nil {
		return HostImport{}, errors.New("the handed over channels are not valid")
	}
	return doc.HostImport, nil
}

// RemoveHostImport removes HostImportFile from stateDir; a missing file is no error.
func RemoveHostImport(stateDir string) error {
	d, err := nofollow.Open(stateDir, "")
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Remove(HostImportFile); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return d.Sync()
}

// Import stores list as the channels of a settings file that has none yet; ErrExists when it has some.
func (s *Settings) Import(list []Channel) error {
	if err := validChannelsFor(list, HostEvents); err != nil {
		return err
	}
	_, err := s.store.Update(func(d settingsDoc) (settingsDoc, error) {
		if len(d.Channels) > 0 {
			return d, ErrExists
		}
		d.Schema, d.Channels = s.schema, withHostEvents(list, defaultEvents(AllEvents), HostEvents[len(AllEvents):]...)
		slices.SortFunc(d.Channels, func(a, b Channel) int { return strings.Compare(a.Name, b.Name) })
		return d, nil
	})
	return err
}
