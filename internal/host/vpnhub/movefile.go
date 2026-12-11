package vpnhub

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// ReadMoveFile reads the file of a moving package: a regular file, no link, of a size that a package has.
func ReadMoveFile(path string) ([]byte, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be opened (a link is refused): %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxMovePackage+1))
	if err != nil || len(data) > MaxMovePackage {
		return nil, fmt.Errorf("%s cannot be read as a moving package", path)
	}
	return data, nil
}
