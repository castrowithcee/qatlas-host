package tui

import (
	"context"
	"sync"
)

// The display name of a fakeBackend lives beside it, as its host backup switch does.
var (
	displayNamesMu sync.Mutex
	displayNames   = map[*fakeBackend]DisplayNameInfo{}
)

func (f *fakeBackend) setDisplayName(info DisplayNameInfo) {
	displayNamesMu.Lock()
	defer displayNamesMu.Unlock()
	displayNames[f] = info
}

func (f *fakeBackend) DisplayName(context.Context) (DisplayNameInfo, error) {
	if err := f.fail("displayname", ""); err != nil {
		return DisplayNameInfo{}, err
	}
	displayNamesMu.Lock()
	defer displayNamesMu.Unlock()
	return displayNames[f], nil
}
