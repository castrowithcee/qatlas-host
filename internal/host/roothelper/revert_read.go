package roothelper

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// OpenOrder is an order that takes a change back at its deadline, as far as its timer file tells: the journal id, when
// the change was made (the id starts with that time) and the deadline.
type OpenOrder struct {
	ID   string
	Made time.Time
	At   time.Time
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
		at, ok := timerDeadline(filepath.Join(dir, e.Name()))
		if !ok {
			continue
		}
		made, _ := time.Parse("20060102T150405.000000Z", id[:len("20060102T150405.000000Z")])
		out = append(out, OpenOrder{ID: id, Made: made, At: at})
	}
	slices.SortFunc(out, func(a, b OpenOrder) int { return a.At.Compare(b.At) })
	return out, nil
}

// timerDeadline reads the time of the OnCalendar line of a timer file that Orders.Add wrote.
func timerDeadline(path string) (time.Time, bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "OnCalendar="); ok {
			t, err := time.Parse(orderTimeLayout, v)
			return t, err == nil
		}
	}
	return time.Time{}, false
}
