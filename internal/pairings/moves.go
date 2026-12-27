package pairings

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// MovesFile holds, in the state folder of the host service, the moves of several stacks this instance leads. It holds no
	// secret and no archive.
	MovesFile = "control-moves.json"
	// movesSchema is the format number of control-moves.json.
	movesSchema = 1
	// maxMoves bounds the moves kept, the ones that are over included.
	maxMoves = 20
)

var (
	// ErrNoMove is an id that no kept move has.
	ErrNoMove = errors.New("there is no move with this id")
	// ErrMovesFull is a new move while as many as may be kept are not over.
	ErrMovesFull = errors.New("too many moves are not over yet")
)

// Move is one move of several stacks, in their order.
type Move struct {
	ID        string      `json:"id"`
	Source    MoveHost    `json:"source"`
	Target    MoveHost    `json:"target"`
	Started   time.Time   `json:"started"`
	Cancelled bool        `json:"cancelled,omitempty"`
	Stacks    []MoveStack `json:"stacks"`
}

// MoveHost is a side of a move: Name as it was called at the start, and the host key that identifies it.
type MoveHost struct {
	Name               string `json:"name"`
	HostKeyFingerprint string `json:"host_key_fingerprint"`
}

// MoveStack is one stack of a move. The id of its handover is kept before the source is asked anything about it.
type MoveStack struct {
	control.ControlMoveProgress
	// Proposed says the source took the proposal of the export, Returning that it began to start the stack again.
	Proposed  bool `json:"proposed,omitempty"`
	Returning bool `json:"returning,omitempty"`
	// Trouble is the kind of what holds the stack up since Since, Tries how often the target gave no valid answer to the
	// question that begins a handover.
	Trouble string    `json:"trouble,omitempty"`
	Since   time.Time `json:"since,omitzero"`
	Tries   int       `json:"tries,omitempty"`
}

// Over reports whether every stack has its result.
func (m Move) Over() bool {
	return !slices.ContainsFunc(m.Stacks, func(s MoveStack) bool { return s.Result == "" })
}

type movesDoc struct {
	Schema int    `json:"schema"`
	Moves  []Move `json:"moves"`
}

var movesForm = form[movesDoc]{
	name: MovesFile,
	decode: func(where string, b []byte) (movesDoc, error) {
		var d movesDoc
		if err := formatnum.CheckJSON(where, "schema", b, movesSchema); err != nil {
			return d, err
		}
		return d, strictDecode(b, &d)
	},
	validate: func(where string, d movesDoc) error {
		for _, m := range d.Moves {
			bad := !control.ValidMoveID(m.ID) || m.Source.HostKeyFingerprint == "" || m.Target.HostKeyFingerprint == "" || len(m.Stacks) == 0 ||
				slices.ContainsFunc(m.Stacks, func(s MoveStack) bool {
					return !control.ValidStationStackName(s.Stack) || s.Handover != "" && !control.ValidHandoverID(s.Handover)
				})
			if bad {
				return fmt.Errorf("%s is damaged", where)
			}
		}
		return formatnum.Check(where, "schema", d.Schema, movesSchema)
	},
}

// movesMu orders the changes within a process, for a Folder does not order those of a file without earlier versions.
var movesMu sync.Mutex

func changeMoves(files Storage, edit func(*movesDoc) error) error {
	movesMu.Lock()
	defer movesMu.Unlock()
	return movesForm.change(files, func(d movesDoc) (movesDoc, error) {
		d.Schema = movesSchema
		return d, edit(&d)
	})
}

// Moves returns the kept moves, the oldest first.
func Moves(files Storage) ([]Move, error) {
	d, err := movesForm.load(files)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return d.Moves, err
}

// AddMove keeps m after check passed with the moves there are. The oldest ones that are over make room.
func AddMove(files Storage, m Move, check func([]Move) error) error {
	return changeMoves(files, func(d *movesDoc) error {
		if err := check(d.Moves); err != nil {
			return err
		}
		for len(d.Moves) >= maxMoves {
			i := slices.IndexFunc(d.Moves, Move.Over)
			if i < 0 {
				return ErrMovesFull
			}
			d.Moves = slices.Delete(d.Moves, i, i+1)
		}
		d.Moves = append(d.Moves, m)
		return nil
	})
}

// ChangeMove changes the move id by edit in one step, which sees what every other process wrote before, and returns it. An
// error of edit leaves it as it is and is returned, but for ErrUnchanged.
func ChangeMove(files Storage, id string, edit func(*Move) error) (Move, error) {
	var out Move
	err := changeMoves(files, func(d *movesDoc) error {
		i := slices.IndexFunc(d.Moves, func(m Move) bool { return m.ID == id })
		if i < 0 {
			return ErrNoMove
		}
		err := edit(&d.Moves[i])
		out = d.Moves[i]
		return err
	})
	return out, err
}
