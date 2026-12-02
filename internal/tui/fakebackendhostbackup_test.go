package tui

import (
	"context"
	"errors"
	"sync"
)

// The host backup switch of a fakeBackend lives beside it, not in the struct: hostBackups holds the file each
// fake reads, and WriteHostSwitch's refusal of a file that cannot be used is kept.
var (
	hostBackupsMu sync.Mutex
	hostBackups   = map[*fakeBackend]HostBackupInfo{}
)

func (f *fakeBackend) setHostBackup(info HostBackupInfo) {
	hostBackupsMu.Lock()
	defer hostBackupsMu.Unlock()
	hostBackups[f] = info
}

func (f *fakeBackend) HostBackup(context.Context) (HostBackupInfo, error) {
	if err := f.fail("hostbackup", ""); err != nil {
		return HostBackupInfo{}, err
	}
	hostBackupsMu.Lock()
	defer hostBackupsMu.Unlock()
	return hostBackups[f], nil
}

func (f *fakeBackend) HostBackupSet(ctx context.Context, on bool) (HostBackupInfo, error) {
	if err := f.actCtx(ctx, "hostbackupset", map[bool]string{true: "on", false: "off"}[on]); err != nil {
		return HostBackupInfo{}, err
	}
	hostBackupsMu.Lock()
	defer hostBackupsMu.Unlock()
	if hostBackups[f].Problem != "" {
		return HostBackupInfo{}, errors.New(hostBackups[f].Problem)
	}
	info := HostBackupInfo{Off: !on, File: hostBackups[f].File}
	hostBackups[f] = info
	return info, nil
}
