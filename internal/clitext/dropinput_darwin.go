package clitext

import "golang.org/x/sys/unix"

func dropInput(fd int) error {
	const fread = 1 // FREAD of sys/fcntl.h: the input queue
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread)
}
