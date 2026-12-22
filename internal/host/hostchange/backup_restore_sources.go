package hostchange

import (
	"bytes"
	"context"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// SourceCheck says what a restore does with one file of package sources of a snapshot: Status is empty when it is to
// be set up, else RestorePresent or RestoreSkipped with the Reason.
type SourceCheck struct {
	File, Status, Reason string
	Hosts                []string
	data                 []byte
	// keys are the key files that are missing on this host, with their content in the snapshot.
	keys []restoreKey
}

type restoreKey struct {
	path string
	data []byte
}

// restoreEnv reads this host for the steps of a restore; tests replace it.
var restoreEnv = pkgmgr.SystemEnv

// CheckRestoreSources reads the files of package sources and their keys out of a snapshot of a backup target and says
// what a restore does with each on this host. All of them are foreign input. It decrypts the key of the target, so
// only root may call it, and it changes nothing.
func CheckRestoreSources(ctx context.Context, target, snapshot string, files []string) ([]SourceCheck, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestorePackages, []string{target, snapshot})
	if err != nil {
		return nil, err
	}
	return checkSources(ctx, name, t, snapshot, files)
}

func checkSources(ctx context.Context, name string, t backuptarget.Target, snapshot string, files []string) ([]SourceCheck, error) {
	env := restoreEnv()
	backend := pkgmgr.BackendName(env)
	configured, err := pkgmgr.Configured(env)
	if err != nil {
		return nil, err
	}
	_, major := pkgmgr.Release(env.FS)
	var out []SourceCheck
	for _, file := range unique(files) {
		c := SourceCheck{File: file, Status: RestoreSkipped}
		if !pkgmgr.ValidSourcePath(backend, file) {
			c.Reason = "it is no file of package sources of this server"
			out = append(out, c)
			continue
		}
		data, ok, err := snapshotFile(ctx, name, t, snapshot, file)
		if err != nil {
			return nil, err
		}
		if !ok {
			c.Reason = "the snapshot does not hold the file"
			out = append(out, c)
			continue
		}
		src := pkgmgr.InspectSource(backend, file, major, data)
		c.Hosts, c.data = src.Hosts, data
		if err := c.judge(ctx, name, t, snapshot, src, configured); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// judge decides what happens with a file that was read: what is here is never replaced.
func (c *SourceCheck) judge(ctx context.Context, name string, t backuptarget.Target, snapshot string, src pkgmgr.SourceFile, configured map[string]string) error {
	if here, ok := hostFile(c.File); ok {
		if bytes.Equal(here, c.data) {
			c.Status = RestorePresent
		} else {
			c.Reason = "a file of this name is here with other content"
		}
		return nil
	}
	if src.Problem != "" {
		c.Reason = src.Problem
		return nil
	}
	if i := slices.IndexFunc(src.Addresses, func(a string) bool { return configured[a] != "" }); i >= 0 {
		c.Status, c.Reason = RestorePresent, configured[src.Addresses[i]]+" sets up the same source"
		return nil
	}
	for _, key := range src.Keys {
		data, ok, err := []byte(nil), false, error(nil)
		if !strings.HasPrefix(key, "/usr/share/") {
			data, ok, err = snapshotFile(ctx, name, t, snapshot, key)
		}
		if err != nil {
			return err
		}
		here, there := hostFile(key)
		switch {
		case there && ok && !bytes.Equal(here, data):
			c.Reason = "another key lies at " + key + " on this server"
		case there:
			continue
		case !ok:
			c.Reason = "its key " + key + " is neither in the snapshot nor on this server"
		case !publicKey(data):
			c.Reason = "its key " + key + " is no public key"
		default:
			c.keys = append(c.keys, restoreKey{path: key, data: data})
			continue
		}
		return nil
	}
	c.Status = ""
	return nil
}

// publicKey reports whether data looks like an OpenPGP public key, armored or binary.
func publicKey(data []byte) bool {
	if bytes.Contains(data, []byte("PRIVATE KEY")) {
		return false
	}
	return bytes.HasPrefix(bytes.TrimSpace(data), []byte("-----BEGIN PGP PUBLIC KEY BLOCK-----")) || (len(data) > 0 && data[0]&0x80 != 0)
}

// write sets the source up, the keys first, and returns the files it created.
func (c SourceCheck) write() (created []string, err error) {
	add := func(p string, data []byte) error {
		if here, ok := hostFile(p); ok && bytes.Equal(here, data) {
			return nil
		}
		if err := createFile(p, data); err != nil {
			return err
		}
		created = append(created, p)
		return nil
	}
	for _, k := range c.keys {
		if err := add(k.path, k.data); err != nil {
			return created, err
		}
	}
	return created, add(c.File, c.data)
}

func removeCreated(files []string) {
	for _, f := range files {
		_ = os.Remove(path.Join(restoreRoot, f))
	}
}
