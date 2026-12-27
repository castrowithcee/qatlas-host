package roothelper

import (
	"fmt"
	"net"
	"slices"

	"golang.org/x/sys/unix"
)

// taskCaps are the capabilities each task keeps; the helper lowers every set to exactly these before it runs.
var taskCaps = map[string][]int{
	TaskAuthEvents: nil, // the journal files belong to root
	TaskOOMEvents:  nil, // the kernel messages in the journal belong to root
	// The socket of fail2ban belongs to root, so its owner opens it without a capability.
	TaskFail2banBans: nil,
	TaskSSHKeys:      {unix.CAP_DAC_READ_SEARCH},
	TaskAdmins:       {unix.CAP_DAC_READ_SEARCH}, // the shadow file and the keys of the users
	TaskPersistence:  {unix.CAP_DAC_READ_SEARCH}, // the units and crontabs of the users
	TaskRevert:       revertCaps,                 // unlike the reading tasks it changes the host, see revertCaps
	// The key file and its folder belong to root, so their owner writes them without a capability; the owner of
	// the new file stays root, which needs no capability either.
	TaskStationPair:  nil,
	TaskStationRekey: nil,
	TaskStationSweep: nil,
}

// capData is the bit set of keep for Capset, the same in all three sets.
func capData(keep []int) (d [2]unix.CapUserData) {
	for _, c := range keep {
		bit := uint32(1) << (c % 32)
		d[c/32].Effective |= bit
		d[c/32].Permitted |= bit
		d[c/32].Inheritable |= bit
	}
	return d
}

// RestrictCapabilities lowers the bounding, permitted, effective and inheritable set of the calling thread to
// keep. The bounding set goes first, because dropping from it needs CAP_SETPCAP, which the permitted set then
// loses too. Both are per thread, so the caller keeps its task on that thread.
func RestrictCapabilities(keep []int) error {
	for c := 0; ; c++ {
		in, err := unix.PrctlRetInt(unix.PR_CAPBSET_READ, uintptr(c), 0, 0, 0)
		if err == unix.EINVAL { // past the last capability of the kernel
			break
		}
		if err != nil {
			return fmt.Errorf("read the bounding set: %w", err)
		}
		if in == 1 && !slices.Contains(keep, c) {
			if err := unix.Prctl(unix.PR_CAPBSET_DROP, uintptr(c), 0, 0, 0); err != nil {
				return fmt.Errorf("drop capability %d from the bounding set: %w", c, err)
			}
		}
	}
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	data := capData(keep)
	if err := unix.Capset(&hdr, &data[0]); err != nil {
		return fmt.Errorf("set the capabilities: %w", err)
	}
	return nil
}

// PeerUID returns the user ID of the process that connected to a Unix socket connection, as the kernel recorded it.
func PeerUID(conn net.Conn) (uint32, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, fmt.Errorf("not a Unix connection")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return cred.Uid, nil
}
