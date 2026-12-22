package hostchange

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// SnapshotRecord is what a snapshot holds that tells about its server. A part the snapshot lacks is empty, as with a
// snapshot that an earlier release made. All of it is foreign input.
type SnapshotRecord struct {
	// Description is the file of the description of the host, Engines the record of the rootless engines and MachineID
	// the machine ID of the old server.
	Description, Engines []byte
	MachineID            string
}

// ReadSnapshotRecord reads the description, the record of the engines and the machine ID out of a snapshot of a backup
// target; a file beyond maxSourceOutput ends with ErrSourceTooLarge. It decrypts the key of the target, so only root may call it, and it changes nothing.
func ReadSnapshotRecord(ctx context.Context, target, snapshot string) (SnapshotRecord, error) {
	name, t, snapshot, err := restoreSource("backup.compare", []string{target, snapshot})
	if err != nil {
		return SnapshotRecord{}, err
	}
	files, err := snapshotFiles(ctx, name, t, snapshot, jobRead)
	rec := SnapshotRecord{Engines: files.engines}
	if err != nil {
		return rec, err
	}
	if rec.MachineID, err = files.machineID(ctx); err != nil {
		return rec, err
	}
	read := func(op func(backuptarget.Repo) []string) ([]byte, error) {
		out, err := sourceOutput(ctx, backuptarget.UnitArgv(name, t, jobRead, op))
		return out, because("read the snapshot "+snapshot+" of the backup target "+name, err)
	}
	list, err := read(func(r backuptarget.Repo) []string { return r.List(snapshot, backuprun.StagingDir) })
	if err != nil || !lists(list, backuprun.DescriptionPath) {
		return rec, err
	}
	rec.Description, err = read(func(r backuptarget.Repo) []string { return r.Cat(snapshot, backuprun.DescriptionPath) })
	return rec, err
}
