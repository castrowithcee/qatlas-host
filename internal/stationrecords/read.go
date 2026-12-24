package stationrecords

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// readAll returns the records by their start and how many cannot be read, which no run changes or removes. Under the lock
// of the folder a new file of a record is one that a crash left, and goes.
func readAll(dir *nofollow.Dir) (recs []Record, unreadable int, err error) {
	names, err := dir.Names()
	if err != nil {
		return nil, 0, err
	}
	for _, name := range names {
		if strings.HasPrefix(name, tempPrefix) {
			_ = dir.Remove(name)
		}
		number, ok := strings.CutSuffix(name, ".json")
		if !ok || !numberPattern.MatchString(number) {
			continue
		}
		rec, err := readRecord(dir, number)
		if err != nil {
			unreadable++
			continue
		}
		recs = append(recs, rec)
	}
	slices.SortStableFunc(recs, func(a, b Record) int { return cmp.Or(a.Started.Compare(b.Started), cmp.Compare(a.Number, b.Number)) })
	return recs, unreadable, nil
}

// readRecord returns the record of number. One that says running is looked at again once its lock is free, since the
// run stores its outcome before it gives up the lock.
func readRecord(dir *nofollow.Dir, number string) (Record, error) {
	rec, free, err := readOnce(dir, number)
	if err == nil && rec.State == control.StationOrderRunning && free {
		if rec, _, err = readOnce(dir, number); err == nil && rec.State == control.StationOrderRunning {
			rec.State = control.StationOrderUnclear
		}
	}
	return rec, err
}

func readOnce(dir *nofollow.Dir, number string) (rec Record, free bool, err error) {
	f, err := openPlain(dir, number+".json")
	if err != nil {
		return Record{}, false, err
	}
	defer func() { _ = f.Close() }()
	if err = decodeFile(f, checkRecord, &rec); err != nil {
		return Record{}, false, err
	}
	if rec.Number != number || !slices.Contains(states, rec.State) {
		return Record{}, false, &formatnum.DamagedError{File: f.Name()}
	}
	return rec, unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) == nil, nil
}

func readMark(dir *nofollow.Dir) (int64, error) {
	f, err := openPlain(dir, MarkFile)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	var m mark
	err = decodeFile(f, checkMark, &m)
	return m.Until, err
}

func openPlain(dir *nofollow.Dir, name string) (*os.File, error) {
	f, err := dir.OpenFile(name, unix.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, cmp.Or(err, fmt.Errorf("%s is not a plain file", f.Name()))
	}
	return f, nil
}

// decodeFile reads f into v once check takes its format number.
func decodeFile(f *os.File, check func(file string, data []byte) error, v any) error {
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return err
	}
	if err := check(f.Name(), data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > maxFile || dec.Decode(v) != nil {
		return &formatnum.DamagedError{File: f.Name()}
	}
	return nil
}
