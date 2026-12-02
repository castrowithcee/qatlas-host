package stacksize

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// Engine is what the measurement asks the container engine of the service, and only that engine.
type Engine interface {
	// VolumeNames maps each volume key of the Compose file to the name of the Docker volume.
	VolumeNames(ctx context.Context, st stacks.Stack) (map[string]string, error)
	// ImageRefs lists the images the Compose file of the stack names.
	ImageRefs(ctx context.Context, st stacks.Stack) ([]string, error)
	// VolumeMountpoint is the folder of a Docker volume on the host.
	VolumeMountpoint(ctx context.Context, volume string) (string, error)
	// ImageSize is the size of a local image in bytes.
	ImageSize(ctx context.Context, ref string) (int64, error)
}

// Measurer takes the sizes of one stack. It does not lock: the Service serializes it.
type Measurer struct {
	Engine Engine
	// BackupDir is where the backups of all stacks are stored, <state dir>/backups.
	BackupDir string
	// Backups lists the backups of a stack, newest first.
	Backups func(stack string) ([]backup.Meta, error)
	// Free returns the bytes available to a process at path; statfs through the nearest existing folder when
	// nil. Tests replace it.
	Free func(path string) (uint64, error)
	// HostBackupOff tells whether the host switched backups off for all stacks; nil means it did not.
	HostBackupOff func() bool
	Limits        Limits
	Now           func() time.Time
}

// Measure measures st. It never fails: a part that cannot be determined is left out and named in Missing, a
// part that ended early is marked AtLeast.
func (m *Measurer) Measure(ctx context.Context, st stacks.Stack) control.StackSize {
	now := time.Now
	if m.Now != nil {
		now = m.Now
	}
	out := control.StackSize{Stack: st.Name, Measured: now().UTC(), Volumes: []control.VolumeSize{}, Images: []control.ImageSize{}}
	abs, err := filepath.Abs(st.Dir)
	if err != nil || st.Dir == "" {
		abs = ""
	}
	m.measureData(ctx, st, abs, &out)
	m.measureEngine(ctx, st, &out)
	m.measureBackups(ctx, st, abs, &out)
	return out
}

func (m *Measurer) tree(ctx context.Context, path string) (control.SizePart, error) {
	return Tree(ctx, path, m.Limits)
}

// measureData adds up the data folders of the stack, the ones a default backup saves; see stacks.Stack.DataDirs.
func (m *Measurer) measureData(ctx context.Context, st stacks.Stack, abs string, out *control.StackSize) {
	var sum control.SizePart
	found := false
	for _, rel := range st.DataDirs() {
		dir, exists, err := stacks.ResolveDir(abs, rel)
		if err != nil {
			out.Missing = append(out.Missing, control.SizeMissingData)
			continue
		}
		if !exists {
			continue
		}
		p, err := m.tree(ctx, dir)
		if err != nil {
			continue
		}
		sum.Bytes += p.Bytes
		sum.AtLeast = sum.AtLeast || p.AtLeast
		found = true
	}
	if found {
		out.Data = &sum
	}
}

func (m *Measurer) measureEngine(ctx context.Context, st stacks.Stack, out *control.StackSize) {
	if m.Engine == nil {
		out.Missing = append(out.Missing, control.SizeMissingVolumes, control.SizeMissingImages)
		return
	}
	if names, err := m.Engine.VolumeNames(ctx, st); err != nil {
		out.Missing = append(out.Missing, control.SizeMissingVolumes)
	} else {
		for _, key := range sortedKeys(names) {
			out.Volumes = append(out.Volumes, m.volume(ctx, key, names[key]))
		}
	}
	refs, err := m.Engine.ImageRefs(ctx, st)
	if err != nil {
		out.Missing = append(out.Missing, control.SizeMissingImages)
		return
	}
	slices.Sort(refs)
	for _, ref := range slices.Compact(refs) {
		img := control.ImageSize{Image: ref}
		if n, err := m.Engine.ImageSize(ctx, ref); err == nil {
			img.Bytes = n
		} else {
			img.AtLeast = true // not in the local store (yet), or not readable
		}
		out.Images = append(out.Images, img)
	}
}

// volume sizes one volume through its mountpoint; what cannot be read counts as a lower bound.
func (m *Measurer) volume(ctx context.Context, key, name string) control.VolumeSize {
	v := control.VolumeSize{Key: key, Volume: name}
	mount, err := m.Engine.VolumeMountpoint(ctx, name)
	if err == nil {
		v.SizePart, err = m.tree(ctx, mount)
	}
	if err != nil {
		v.SizePart = control.SizePart{AtLeast: true}
	}
	return v
}

func (m *Measurer) measureBackups(ctx context.Context, st stacks.Stack, abs string, out *control.StackSize) {
	out.Expected.From = control.ExpectedFromNone
	plan := stacks.EffectiveBackup(st, m.HostBackupOff != nil && m.HostBackupOff())
	if m.Backups != nil {
		list, _ := m.Backups(st.Name)
		for _, b := range list {
			if b.Incomplete {
				continue
			}
			out.LastBackup = &control.BackupSize{ID: b.ID, Created: b.Created, Bytes: b.Size()}
			if plan.Rules != nil {
				out.Expected = control.ExpectedBackup{SizePart: control.SizePart{Bytes: b.Size()}, From: control.ExpectedFromBackup}
			}
			break
		}
	}
	if out.LastBackup == nil && plan.Rules != nil {
		out.Expected = m.fromSettings(ctx, plan.Rules, abs, out.Volumes)
		if plan.Source == stacks.BackupDefault {
			out.Expected.From = control.ExpectedFromDefault
		}
	}
	free := m.Free
	if free == nil {
		free = freeBytes
	}
	if n, err := free(m.BackupDir); err == nil {
		v := int64(min(n, 1<<62))
		out.Free = &v
		out.Low = v < out.Expected.Bytes
	} else {
		out.Missing = append(out.Missing, control.SizeMissingFree)
	}
}

// fromSettings adds up the data folders and volumes the backup rules name; a part that cannot be sized
// makes the sum a lower bound. The command output of a backup is not known beforehand and not counted.
func (m *Measurer) fromSettings(ctx context.Context, b *stacks.Backup, abs string, vols []control.VolumeSize) control.ExpectedBackup {
	e := control.ExpectedBackup{From: control.ExpectedFromSettings}
	add := func(p control.SizePart) {
		e.Bytes += p.Bytes
		e.AtLeast = e.AtLeast || p.AtLeast
	}
	for _, rel := range b.Paths {
		dir, exists, err := stacks.ResolveDir(abs, rel)
		if err != nil {
			e.AtLeast = true
			continue
		}
		if !exists {
			continue
		}
		p, err := m.tree(ctx, dir)
		if err != nil {
			continue
		}
		add(p)
	}
	for _, key := range b.Volumes {
		i := slices.IndexFunc(vols, func(v control.VolumeSize) bool { return v.Key == key })
		if i < 0 {
			e.AtLeast = true
			continue
		}
		add(vols[i].SizePart)
	}
	return e
}

// freeBytes is the space available to a process at path, read at the nearest folder above it that exists, since
// the backup store is created with the first backup.
func freeBytes(path string) (uint64, error) {
	for {
		var st syscall.Statfs_t
		err := syscall.Statfs(path, &st)
		if err == nil {
			return st.Bavail * uint64(st.Bsize), nil
		}
		parent := filepath.Dir(path)
		if !errors.Is(err, fs.ErrNotExist) || parent == path {
			return 0, err
		}
		path = parent
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
