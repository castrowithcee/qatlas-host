package nofollow

import (
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// maxLink is the longest target of a link Linux keeps.
const maxLink = 4096

// Stat describes the folder itself, with the owner and all mode bits in Sys.
func (d *Dir) Stat() (fs.FileInfo, error) {
	f, err := d.File()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

// File opens the folder itself once more, for what a Dir does not read.
func (d *Dir) File() (*os.File, error) {
	fd, err := unix.Openat(d.fd, ".", dirFlags, 0)
	if err != nil {
		return nil, &Error{"stat", d.path, err}
	}
	return os.NewFile(uintptr(fd), d.path), nil
}

// Readlink returns the target of the child link name as it is written; nothing follows it.
func (d *Dir) Readlink(name string) (string, error) {
	if err := d.check("read", name); err != nil {
		return "", err
	}
	buf := make([]byte, maxLink)
	n, err := unix.Readlinkat(d.fd, name, buf)
	if err != nil {
		return "", &Error{"read", d.join(name), err}
	}
	return string(buf[:n]), nil
}
