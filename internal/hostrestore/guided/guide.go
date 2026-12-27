package guided

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Refusals of a guide. A bad argument is a *hostchange.ArgumentError.
var (
	// ErrNotStarted means that no snapshot is chosen yet.
	ErrNotStarted = errors.New("no guided restore has started on this server")
	// ErrOtherSnapshot means that a restore from another snapshot has progress already.
	ErrOtherSnapshot = errors.New("a guided restore from another snapshot has progress on this server")
)

// Guide leads the restore of this server. Only root can use it.
type Guide struct {
	// Dir holds the progress and Marker says that it is not finished; an empty Marker is none.
	Dir, Marker string
	// MachineID is the ID of this server and BootID that of its present boot; only a hash of the first is stored.
	MachineID, BootID string
	Now               func() time.Time
	Journal           func() (Journal, error)
	// Targets lists the connected backup targets and BackupOn tells whether the regular backup is on.
	Targets  func() ([]string, error)
	BackupOn func() (bool, error)
	// Scrub removes the secret input of a run from a text; nil means that there is none.
	Scrub func(string) string
}

func (g Guide) store() store {
	sum := sha256.Sum256([]byte("qhost guided restore\n" + strings.TrimSpace(g.MachineID)))
	return store{dir: g.Dir, host: hex.EncodeToString(sum[:8]), mark: g.mark}
}

// Read is the restore as it stands now. It changes nothing but the marker of a restore that turns out to be finished.
func (g Guide) Read() (View, error) {
	s := g.store()
	p, err := s.load()
	if err != nil {
		return View{}, err
	}
	f := facts{boot: g.BootID}
	if f.targets, err = g.Targets(); err != nil {
		return View{}, fmt.Errorf("read the backup targets: %w", err)
	}
	if f.backupOn, err = g.BackupOn(); err != nil {
		return View{}, fmt.Errorf("read the regular backup: %w", err)
	}
	if p != nil {
		if err := g.settle(s, p); err != nil {
			return View{}, err
		}
	}
	v := view(p, f)
	if p != nil && !v.pending() {
		if err := g.mark(false); err != nil {
			return View{}, fmt.Errorf("remove the mark of the guided restore: %w", err)
		}
	}
	return v, nil
}

func (g Guide) settle(s store, p *progress) error {
	if len(p.Steps) == 0 {
		return nil
	}
	running, err := s.running()
	if err != nil {
		return err
	}
	j, err := g.Journal()
	if err != nil {
		return err
	}
	return p.settle(j, running, g.Now())
}

// Start begins a restore from the snapshot. The same one again keeps its progress.
func (g Guide) Start(target, snapshot string) error {
	if !backuptarget.ValidName(target) || !backuptarget.ValidSnapshot(snapshot) {
		return hostchange.Argf("a guided restore takes the name of a backup target and a snapshot as 'qhost backup target snapshots' lists it")
	}
	targets, err := g.Targets()
	if err != nil {
		return err
	}
	if !slices.Contains(targets, target) {
		return hostchange.Argf("there is no backup target %s", target)
	}
	return g.store().edit(func(p *progress) (*progress, error) {
		switch {
		case p == nil:
			return &progress{Target: target, Snapshot: snapshot, Started: g.Now().UTC(), Steps: map[ID]*record{}}, nil
		case p.Target != target || !sameSnapshot(p.Snapshot, snapshot):
			return nil, fmt.Errorf("%w: %s of the target %s", ErrOtherSnapshot, p.Snapshot, p.Target)
		}
		return p, nil
	})
}

// Skip leaves steps out. A skipped step can be run at any time.
func (g Guide) Skip(ids ...ID) error {
	return g.set(Skipped, ids, func(s Step) error {
		if s.ID == StepTarget || s.ID == StepSnapshot {
			return hostchange.Argf("every step needs the step %s", s.ID)
		}
		return nil
	})
}

// Finish marks steps as done that only a person can tell about.
func (g Guide) Finish(ids ...ID) error {
	return g.set(Done, ids, func(s Step) error {
		if !s.Manual {
			return hostchange.Argf("the step %s is done once its command ran", s.ID)
		}
		return nil
	})
}

func (g Guide) set(state State, ids []ID, check func(Step) error) error {
	for _, id := range ids {
		s, ok := Lookup(id)
		if !ok {
			return hostchange.Argf("%q is no step", string(id))
		}
		if err := check(s); err != nil {
			return err
		}
	}
	st := g.store()
	return st.edit(func(p *progress) (*progress, error) {
		if p == nil {
			return nil, ErrNotStarted
		}
		if err := g.settle(st, p); err != nil {
			return nil, err
		}
		for _, id := range ids {
			r := p.Steps[id]
			switch {
			case r == nil:
				r = &record{}
			case r.State == Waiting && r.unfinished:
				return nil, hostchange.Argf("the change of the step %s did not finish and is still to be taken back", id)
			case r.State == Running || r.State == Waiting:
				return nil, hostchange.Argf("the step %s %s", id, map[State]string{Running: "runs right now", Waiting: "waits for its confirmation"}[r.State])
			case r.State == Done:
				continue
			}
			p.Steps[id] = &record{State: state, Choice: r.Choice, Ended: g.Now().UTC()}
		}
		return p, nil
	})
}

// Discard forgets the progress, also one that cannot be used. It changes nothing else on the server.
func (g Guide) Discard() error {
	if err := g.store().discard(); err != nil {
		return err
	}
	return g.mark(false)
}

var hexSnapshot = regexp.MustCompile(`^[0-9a-f]+$`)

// sameSnapshot also takes a short and a long ID of restic for the same snapshot.
func sameSnapshot(a, b string) bool {
	return a == b || hexSnapshot.MatchString(a) && hexSnapshot.MatchString(b) && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}
