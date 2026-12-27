package roothelper

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// OpenOrder is an order that takes a change back at its deadline, as far as its timer file tells: the journal id, when
// the change was made (the id starts with that time), the deadline and whether the change is known not to stand: it still
// runs, was cut off or could not be taken back, so it cannot be confirmed.
type OpenOrder struct {
	ID         string
	Made       time.Time
	At         time.Time
	Unfinished bool
}

// ReadOrders lists the orders in the unit directory dir, empty for DefaultUnitDir, sorted by deadline. It reads only
// the timer files, which every user may read, so no one needs more rights than for looking at the unit directory; the
// journal that names the action stays with root. A timer file that cannot be read or has no deadline is left out.
func ReadOrders(dir string) ([]OpenOrder, error) {
	if dir == "" {
		dir = DefaultUnitDir
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []OpenOrder
	for _, e := range entries {
		id, ok := OrderID(e.Name())
		if !ok || !strings.HasSuffix(e.Name(), ".timer") || e.Type() != 0 {
			continue
		}
		at, unfinished, ok := readTimer(filepath.Join(dir, e.Name()))
		if !ok {
			continue
		}
		made, _ := time.Parse("20060102T150405.000000Z", id[:len("20060102T150405.000000Z")])
		out = append(out, OpenOrder{ID: id, Made: made, At: at, Unfinished: unfinished})
	}
	slices.SortFunc(out, func(a, b OpenOrder) int { return a.At.Compare(b.At) })
	return out, nil
}

// readTimer reads the state of the change and the time of the OnCalendar line from a timer file that Orders.Add wrote.
func readTimer(path string) (at time.Time, unfinished, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false, false
	}
	defer f.Close()
	return parseTimer(f)
}

func parseTimer(r io.Reader) (at time.Time, unfinished, ok bool) {
	s := bufio.NewScanner(r)
	var err error
	for s.Scan() {
		if s.Text() == stateUnfinished {
			unfinished = true
		}
		if v, found := strings.CutPrefix(s.Text(), "OnCalendar="); found {
			at, err = time.Parse(orderTimeLayout, v)
			return at, unfinished, err == nil
		}
	}
	return time.Time{}, false, false
}

// WritesOrder reports whether content is what Orders.Add writes to the unit file at path in the default folder.
func WritesOrder(path string, content []byte) bool {
	id, ok := OrderID(filepath.Base(path))
	if !ok || filepath.Dir(path) != DefaultUnitDir {
		return false
	}
	if strings.HasSuffix(path, ".service") {
		return string(content) == fmt.Sprintf(revertService, id)
	}
	at, unfinished, ok := parseTimer(bytes.NewReader(content))
	return ok && string(content) == timerText(id, at, !unfinished)
}
