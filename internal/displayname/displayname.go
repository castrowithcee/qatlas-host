// Package displayname holds the display name of the host: a short text for people that notifications and the
// terminal interface show next to the host name of the system, which it never changes.
package displayname

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// FilePath is the production path of the display name. Like the host window it is owned by root, written only by
// the client running under sudo and read afresh by the host service and every deploy service instance. It lies in
// the configuration folder every instance can read and holds no secret.
const FilePath = "/etc/qhost-deploy/display-name.json"

// MaxRunes is the longest display name in characters.
const MaxRunes = 64

const schema = 1

// ErrFile is a display name file that cannot be used: its format number is not read by this version or its content
// is malformed. The file is never changed because of it.
var ErrFile = errors.New("the display name file cannot be used")

type doc struct {
	Schema int    `json:"schema"`
	Name   string `json:"name"`
}

// Parse checks s as a display name and returns it without the spaces around it. The empty name is valid and
// means none. A name is at most MaxRunes characters of valid text without control, format or line separator
// characters.
func Parse(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", errors.New("the display name is not valid text")
	}
	if utf8.RuneCountInString(s) > MaxRunes {
		return "", fmt.Errorf("the display name is longer than %d characters", MaxRunes)
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return "", errors.New("the display name must not contain control characters")
		}
	}
	return s, nil
}

// Read returns the display name in the file at path, empty when the file does not exist or holds none. A file that
// cannot be used is an error that matches ErrFile, or the format number error when its number is unknown.
func Read(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if err := formatnum.CheckJSON(path, "schema", data, schema); err != nil {
		return "", err
	}
	var d doc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil {
		return "", fmt.Errorf("%w: %s is malformed", ErrFile, path)
	}
	if n, err := Parse(d.Name); err != nil || n != d.Name {
		return "", fmt.Errorf("%w: %s holds an invalid name", ErrFile, path)
	}
	return d.Name, nil
}

// Write stores name, checked by Parse, in the file at path; an empty name clears it. A file that exists but
// cannot be used is refused and kept. It returns the name as stored.
func Write(path, name string) (string, error) {
	name, err := Parse(name)
	if err != nil {
		return "", err
	}
	if _, err := Read(path); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(doc{Schema: schema, Name: name}, "", "  ")
	if err != nil {
		return "", err
	}
	return name, window.WriteHostFile(path, append(data, '\n'))
}

// Reader returns a function that reads the name at path for every call, so a change applies without a restart. A
// file that cannot be used gives no name, so nothing is held back because of it, and is logged as a warning.
func Reader(path string, log *slog.Logger) func() string {
	return func() string {
		name, err := Read(path)
		if err != nil {
			if log != nil {
				log.Warn("the display name is not used", "error", err.Error())
			}
			return ""
		}
		return name
	}
}

// Label is the name followed by host in brackets, or host alone when there is no name.
func Label(name, host string) string {
	if name == "" {
		return host
	}
	if host == "" {
		return name
	}
	return name + " (" + host + ")"
}
