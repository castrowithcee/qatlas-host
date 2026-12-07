// Package appnet keeps the join of a service to the network it shares with the reverse proxy: one Docker
// network per stack that connects the proxy and this stack only. The join is a compose file of qhost's own in
// the state of the deploy instance, outside every repository, which docker compose gets as its last file;
// the compose files of the user stay untouched. A join that the user's own compose files already hold (an
// external network of the same name) needs no file and is reported as such.
//
// The file is the whole record. It carries its format number as the top-level field x-qhost-format, which
// Compose ignores like every x- field, so there is no second file that could drift from it. A file with an
// unknown or missing number is refused and never rewritten.
package appnet

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	dirName = "networks"
	// formatField carries the format number of the file; fileFormat is the one this version reads and writes.
	formatField = "x-qhost-format"
	fileFormat  = 1
	maxFileSize = 64 << 10
)

// ErrNotJoinable matches the refusal to join a service that has no network of its own to share, or that does
// not exist.
var ErrNotJoinable = errors.New("the service cannot join the proxy network")

// ErrNotAdoptable matches the refusal to take over a join the compose files do not hold, or to choose among
// several services without a name.
var ErrNotAdoptable = errors.New("the join cannot be taken over")

// State is how a stack is joined to its proxy network.
type State string

const (
	// StateNone means no join.
	StateNone State = "none"
	// StateFile means qhost's own file joins the service.
	StateFile State = "file"
	// StateCompose means the compose files of the stack already hold the join.
	StateCompose State = "compose"
)

// Status is the join of one stack.
type Status struct {
	State State
	// Network is the Docker network of the stack, whatever the state.
	Network string
	// Services are the services joined: the one of the file, or those the compose files join. Empty for none.
	Services []string
	// Problem is set for StateFile when the file cannot be passed to Compose because its service is gone or
	// cannot join any more; the file is then not passed and the join does nothing.
	Problem string
}

// Store keeps the files below the state directory of one deploy instance. A nil *Store has no joins.
type Store struct{ stateDir string }

// Open returns the store below stateDir, an absolute path; the store of an empty one is nil and has no
// joins. Nothing is read or created.
func Open(stateDir string) *Store {
	if stateDir == "" {
		return nil
	}
	return &Store{stateDir: filepath.Clean(stateDir)}
}

// sourceName is the folder below networks for the source of st: its working copy, written like the id of
// the source (/srv/stacks becomes srv-stacks).
func sourceName(st stacks.Stack) string {
	root := filepath.Clean(st.Dir)
	if st.Folder != stacks.RootFolder {
		root = filepath.Dir(root)
	}
	return strings.ReplaceAll(strings.TrimPrefix(root, "/"), "/", "-")
}

func fileName(st stacks.Stack) string { return st.Name + ".yml" }

// Path is where the file of st is or would be kept, for messages to administrators.
func (s *Store) Path(st stacks.Stack) string { return s.path(st) }

func (s *Store) path(st stacks.Stack) string {
	return filepath.Join(s.stateDir, dirName, sourceName(st), fileName(st))
}

// record is the file as read: the one service it joins and the bytes.
type record struct {
	service string
	data    []byte
}

// read returns the record of st; nil when it has none. A file with an unknown or missing number is an error
// of package formatnum.
func (s *Store) read(st stacks.Stack) (*record, error) {
	if !filepath.IsAbs(s.stateDir) || filepath.Clean(s.stateDir) != s.stateDir {
		return nil, errors.New("the state directory is not an absolute clean path")
	}
	d, err := nofollow.Open(s.stateDir, dirName+"/"+sourceName(st))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer d.Close()
	f, err := d.OpenFile(fileName(st), os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	path := s.path(st)
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s: larger than %d bytes; the file is left unchanged, move it aside to start afresh", path, maxFileSize)
	}
	var head struct {
		Format int `yaml:"x-qhost-format"`
	}
	if err := yaml.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("%s: the file is damaged and holds no readable YAML; the file is left unchanged, move it aside to start afresh", path)
	}
	if err := formatnum.Check(path, formatField, head.Format, fileFormat); err != nil {
		return nil, err
	}
	var doc struct {
		Services map[string]yaml.Node `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Services) != 1 {
		return nil, fmt.Errorf("%s: the file does not join exactly one service; the file is left unchanged, move it aside to start afresh", path)
	}
	for name := range doc.Services {
		return &record{service: name, data: data}, nil
	}
	return nil, nil
}

// write replaces the file of st atomically, below folders made with rights for the owner only and without
// following a link.
func (s *Store) write(st stacks.Stack, data []byte) error {
	d, err := nofollow.Open(s.stateDir, "")
	if err != nil {
		return err
	}
	defer d.Close()
	for _, name := range []string{dirName, sourceName(st)} {
		sub, err := d.MkdirSub(name, 0o700)
		if err != nil {
			return err
		}
		defer sub.Close()
		d = sub
	}
	f, err := d.CreateTemp("."+st.Name+".*.tmp", 0o600)
	if err != nil {
		return err
	}
	tmp := filepath.Base(f.Name())
	err = f.Chmod(0o600)
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = d.Rename(tmp, fileName(st))
	}
	if err != nil {
		_ = d.Remove(tmp)
	}
	return err
}

// Set joins service of st to its proxy network by writing the file, replacing a join of another service. It
// refuses a service that cannot join, see ErrNotJoinable, and a file with an unknown format number.
func (s *Store) Set(st stacks.Stack, service string) error {
	if err := usable(st); err != nil {
		return err
	}
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		return err
	}
	if err := joinable(st.Name, service, view); err != nil {
		return err
	}
	if _, err := s.read(st); err != nil {
		return err
	}
	return s.write(st, fileText(st.Name, service, view))
}

// Remove deletes the file of st. A stack without a file is no error; a file with an unknown format number is
// refused.
func (s *Store) Remove(st stacks.Stack) error {
	rec, err := s.read(st)
	if err != nil || rec == nil {
		return err
	}
	d, err := nofollow.Open(s.stateDir, dirName+"/"+sourceName(st))
	if err != nil {
		return err
	}
	defer d.Close()
	if err := d.Remove(fileName(st)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Status reports the join of st. A join in the compose files wins over the file: the file is then not passed.
func (s *Store) Status(st stacks.Stack) (Status, error) {
	out := Status{State: StateNone, Network: NetworkName(st.Name)}
	if err := usable(st); err != nil {
		return out, err
	}
	rec, err := s.read(st)
	if err != nil {
		return out, err
	}
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		return out, err
	}
	switch in := joinedServices(st.Name, view); {
	case len(in) > 0:
		out.State, out.Services = StateCompose, in
	case rec != nil:
		out.State, out.Services = StateFile, []string{rec.service}
		if err := joinable(st.Name, rec.service, view); err != nil {
			out.Problem = err.Error()
		}
	}
	return out, nil
}

// Adopt keeps a join the compose files hold as the file as well, so that it stays when the user removes the
// lines from the compose file, which the user does afterwards. service names the joined service and may be
// empty when exactly one is joined.
func (s *Store) Adopt(st stacks.Stack, service string) error {
	status, err := s.Status(st)
	if err != nil {
		return err
	}
	if status.State != StateCompose {
		return fmt.Errorf("%w: stack %s has no join to %s in its compose files, so there is nothing to take over", ErrNotAdoptable, st.Name, status.Network)
	}
	switch {
	case service == "" && len(status.Services) == 1:
		service = status.Services[0]
	case service == "":
		return fmt.Errorf("%w: services %s of stack %s join %s; say which one to keep", ErrNotAdoptable, strings.Join(status.Services, ", "), st.Name, status.Network)
	case !slices.Contains(status.Services, service):
		return fmt.Errorf("%w: service %s of stack %s does not join %s in its compose files; the services that do are %s", ErrNotAdoptable, service, st.Name, status.Network, strings.Join(status.Services, ", "))
	}
	return s.Set(st, service)
}

// With returns st with its file added as the last compose file, the way every call to docker compose must
// get it. It returns st unchanged for a stack without a file, without reading its compose files, for a join
// the compose files hold themselves, and for a file whose service cannot join any more. It rewrites the
// file when the compose files changed what it must say, because the file is a function of them: the service
// gets default named only while it has no network of its own.
func (s *Store) With(st stacks.Stack) (stacks.Stack, error) {
	if s == nil || st.Err != nil || st.Dir == "" {
		return st, nil
	}
	rec, err := s.read(st)
	if err != nil || rec == nil {
		return st, err
	}
	view, err := stacks.ReadNetworks(st.Dir, st.ComposeFiles)
	if err != nil {
		return st, err
	}
	if len(joinedServices(st.Name, view)) > 0 || joinable(st.Name, rec.service, view) != nil {
		return st, nil
	}
	if want := fileText(st.Name, rec.service, view); !bytes.Equal(want, rec.data) {
		if err := s.write(st, want); err != nil {
			return st, err
		}
	}
	st.ExtraComposeFiles = append(slices.Clone(st.ExtraComposeFiles), s.path(st))
	return st, nil
}

func usable(st stacks.Stack) error {
	if st.Err != nil {
		return fmt.Errorf("stack %s cannot be read: %w", st.Name, st.Err)
	}
	if st.Dir == "" || st.Name == "" {
		return errors.New("stack has no directory or name")
	}
	return nil
}
