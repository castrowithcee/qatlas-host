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
	fd, err := unix.Openat(d.fd, ".", dirFlags, 0)
	if err != nil {
		return nil, &Error{"stat", d.path, err}
	}
	f := os.NewFile(uintptr(fd), d.path)
	defer f.Close()
	return f.Stat()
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
