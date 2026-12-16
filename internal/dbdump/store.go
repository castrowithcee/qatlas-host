package dbdump

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

// The rights of the dumps: they hold the data of the databases, so only the owner of the service reads them.
const (
	dirMode  = 0o700
	fileMode = 0o600
)

// ResultFile is the result of the last run in the folder of the store; no stack name holds a dot, so no stack
// folder takes its name.
const ResultFile = "result.json"

var (
	stackName   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	serviceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,62}$`)
)

// The folders of the dumps in the state folder of a deploy service: DirName holds the last dump of each stack, which
// the regular backup saves; StageDirName the dumps a restore leaves there to load, a folder per stack; ExportDirName the
// dumps made for the export of a stack, removed once the archive holds them.
const (
	DirName       = "dumps"
	StageDirName  = "restore"
	ExportDirName = "export"
)

// ValidStack reports whether a stack name can name a folder of the store.
func ValidStack(name string) bool { return stackName.MatchString(name) }

// ValidService reports whether a Compose service name can name a file of the store.
func ValidService(name string) bool { return serviceName.MatchString(name) }

// Store keeps the last dump of each database container below Dir, a folder per stack. Nothing it writes follows a
// link, and its folders and files are for the owner only.
type Store struct {
	// Dir is the absolute folder of the store, below a folder that exists.
	Dir string
}

func (s Store) open() (*nofollow.Dir, error) {
	parent, err := nofollow.Open(filepath.Dir(s.Dir), "")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.MkdirSub(filepath.Base(s.Dir), dirMode)
}

// Save writes the dump of the Compose service service of stack, of a database of kind k, with write and replaces
// the dump before only once write succeeded. A failed write leaves no dump of the service, so the store never
// passes an older dump off as the last one. It answers the path and the size of the dump.
func (s Store) Save(stack, service string, k Kind, write func(io.Writer) error) (string, int64, error) {
	if !ValidService(service) {
		return "", 0, errors.New("the stack or service name cannot name a file of the store")
	}
	return s.SaveFile(stack, FileName(service, k), write)
}

// SaveFile is Save for a file called name in the folder of stack, such as the output of the command of a stack.
func (s Store) SaveFile(stack, name string, write func(io.Writer) error) (string, int64, error) {
	if !stackName.MatchString(stack) || !ValidService(name) {
		return "", 0, errors.New("the stack or file name cannot name a file of the store")
	}
	root, err := s.open()
	if err != nil {
		return "", 0, err
	}
	defer root.Close()
	dir, err := root.MkdirSub(stack, dirMode)
	if err != nil {
		return "", 0, err
	}
	defer dir.Close()
	if err := dir.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", 0, err
	}
	f, err := dir.CreateTemp("."+name+".*", fileMode)
	if err != nil {
		return "", 0, err
	}
	tmp := filepath.Base(f.Name())
	size, err := writeFile(f, write)
	if err == nil {
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		_ = dir.Remove(tmp)
		return "", 0, err
	}
	return filepath.Join(dir.Path(), name), size, dir.Sync()
}

// Remove deletes the folder of stack with all its dumps; a missing one is no error.
func (s Store) Remove(stack string) error {
	if !stackName.MatchString(stack) {
		return errors.New("the stack name cannot name a folder of the store")
	}
	root, err := s.open()
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(stack)
}

// writeFile gives f the rights of a dump, writes it with write and closes it; it answers the size written.
func writeFile(f *os.File, write func(io.Writer) error) (int64, error) {
	err := f.Chmod(fileMode)
	if err == nil {
		err = write(f)
	}
	var size int64
	if err == nil {
		size, err = f.Seek(0, io.SeekCurrent)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return size, err
}

// Keep removes from the store every stack folder that is not in keep and, in the folders of keep, every file that
// is not named there, so the store holds the dumps of the last run only. A file of keep that was not written stays
// absent.
func (s Store) Keep(keep map[string][]string) error {
	root, err := s.open()
	if err != nil {
		return err
	}
	defer root.Close()
	names, err := root.Names()
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range names {
		files, ok := keep[n]
		switch {
		case n == ResultFile || n == "."+ResultFile+".tmp":
		case !ok:
			errs = append(errs, root.RemoveAll(n))
		default:
			errs = append(errs, keepFiles(root, n, files))
		}
	}
	return errors.Join(errs...)
}

func keepFiles(root *nofollow.Dir, stack string, files []string) error {
	dir, err := root.Sub(stack)
	if err != nil {
		return root.RemoveAll(stack)
	}
	defer dir.Close()
	names, err := dir.Names()
	if err != nil {
		return err
	}
	var errs []error
	for _, n := range names {
		if !slices.Contains(files, n) {
			errs = append(errs, dir.RemoveAll(n))
		}
	}
	return errors.Join(errs...)
}

// WriteResult replaces the result file of the store with data, for the owner only.
func (s Store) WriteResult(data []byte) error {
	root, err := s.open()
	if err != nil {
		return err
	}
	defer root.Close()
	tmp := "." + ResultFile + ".tmp"
	_ = root.Remove(tmp)
	f, err := root.Create(tmp, fileMode)
	if err != nil {
		return err
	}
	if _, err := writeFile(f, func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
		_ = root.Remove(tmp)
		return err
	}
	return root.Rename(tmp, ResultFile)
}

// maxResult bounds the result file read back.
const maxResult = 4 << 20

// ReadResult reads the result file of the last run; fs.ErrNotExist when no run has left one.
func (s Store) ReadResult() ([]byte, error) {
	dir, err := nofollow.Open(filepath.Dir(s.Dir), filepath.Base(s.Dir))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.OpenFile(ResultFile, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxResult))
}
