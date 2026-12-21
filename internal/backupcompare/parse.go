// Package backupcompare compares the description of the host that a snapshot holds with this server and plans what a
// restore does with each part. It never changes anything and never blocks: a finding says what could happen and what a
// person can do. The description comes from a backup, so it is foreign input: Parse checks it strictly and bounds it,
// and every text of a report that comes from it is masked for display.
package backupcompare

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// The bounds of a description. A real one is far below them.
const (
	// MaxBytes is the largest description Parse reads.
	MaxBytes = 2 << 20
	// maxString is the most bytes of any text in it.
	maxString = 1024
	// maxItems is the most entries of any list or map in it.
	maxItems = 20000
	// maxShown is the most runes of a foreign text that a report shows.
	maxShown = 80
)

// Errors of Parse. They never quote the content.
var (
	ErrTooLarge = errors.New("the description is larger than the limit")
	ErrNewer    = errors.New("the description has a newer format than this program reads")
	ErrInvalid  = errors.New("the description is damaged or does not fit its format")
)

// Parse reads the description of a snapshot strictly: one JSON object of this format, no unknown field, no text or
// list beyond the bounds and no number out of its range.
func Parse(data []byte) (hostdescription.Description, error) {
	var d hostdescription.Description
	if len(data) > MaxBytes {
		return d, ErrTooLarge
	}
	if !utf8.Valid(data) {
		return d, ErrInvalid
	}
	var head struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return d, ErrInvalid
	}
	if head.Format > hostdescription.Format {
		return d, ErrNewer
	}
	if head.Format != hostdescription.Format {
		return d, ErrInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return hostdescription.Description{}, ErrInvalid
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return hostdescription.Description{}, ErrInvalid
	}
	if err := checkBounds(reflect.ValueOf(d)); err != nil || checkNumbers(d) != nil {
		return hostdescription.Description{}, ErrInvalid
	}
	return d, nil
}

func checkBounds(v reflect.Value) error {
	switch v.Kind() {
	case reflect.String:
		if len(v.String()) > maxString || !utf8.ValidString(v.String()) {
			return ErrInvalid
		}
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			return checkBounds(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if err := checkBounds(v.Field(i)); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array, reflect.Map:
		return checkList(v)
	}
	return nil
}

func checkList(v reflect.Value) error {
	if v.Len() > maxItems {
		return ErrInvalid
	}
	if v.Kind() == reflect.Map {
		for it := v.MapRange(); it.Next(); {
			if err := errors.Join(checkBounds(it.Key()), checkBounds(it.Value())); err != nil {
				return err
			}
		}
		return nil
	}
	for i := range v.Len() {
		if err := checkBounds(v.Index(i)); err != nil {
			return err
		}
	}
	return nil
}

// checkNumbers refuses what no host has: a negative size or load, a number or port out of range.
func checkNumbers(d hostdescription.Description) error {
	if !sizesOK(d) || !loadsOK(d) || !numbersOK(d) {
		return ErrInvalid
	}
	return nil
}

func sizesOK(d hostdescription.Description) bool {
	for _, s := range append(slices.Clone(d.Needs.Paths), d.Needs.Volumes...) {
		if s.Bytes < 0 || s.Files < 0 {
			return false
		}
	}
	for _, f := range d.Hardware.Filesystems {
		if f.UsedBytes > f.TotalBytes || f.FreeBytes > f.TotalBytes {
			return false
		}
	}
	return true
}

func loadsOK(d hostdescription.Description) bool {
	loads := []*hostdescription.Load{d.Needs.Host}
	for _, s := range d.Needs.Stacks {
		loads = append(loads, &s.Load)
	}
	for _, l := range loads {
		if l == nil {
			continue
		}
		for _, v := range []*hostdescription.Values{l.CPUCores, l.MemoryBytes, l.SwapBytes} {
			if v != nil && !(v.Typical >= 0 && v.Peak >= v.Typical) {
				return false
			}
		}
	}
	return true
}

// numbersOK checks the numbers of accounts, groups, ports and cores against the range the system allows.
func numbersOK(d hostdescription.Description) bool {
	const maxID, maxPort = 1<<32 - 2, 65535
	for _, a := range d.Access.Accounts {
		if a.UID < 0 || int64(a.UID) > maxID {
			return false
		}
	}
	for _, g := range d.Access.Groups {
		if g.GID < 0 || int64(g.GID) > maxID {
			return false
		}
	}
	ports := slices.Clone(d.Access.SSHPorts)
	for _, p := range d.Network.Ports {
		ports = append(ports, p.Port)
	}
	if slices.ContainsFunc(ports, func(p int) bool { return p < 1 || p > maxPort }) {
		return false
	}
	return d.Hardware.CPU == nil || (d.Hardware.CPU.Cores >= 0 && d.Hardware.CPU.Cores <= 1<<20)
}

// Mask makes a foreign text safe to show: invalid bytes and every character that is not printable, such as control
// and direction marks, become U+FFFD, and a long text is cut. It is applied to everything a report takes from a
// description.
func Mask(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.ToValidUTF8(s, "\uFFFD") {
		if n == maxShown {
			b.WriteString("…")
			break
		}
		if !unicode.IsPrint(r) {
			r = '\uFFFD'
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func masked(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		if s, ok := a.(string); ok {
			a = Mask(s)
		}
		out[i] = a
	}
	return out
}

func values(args []any) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = fmt.Sprint(a)
	}
	return out
}
