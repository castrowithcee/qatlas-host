package hostproposal

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Measure is one change of the host that answers a suspicion of a break-in.
type Measure struct {
	Action string
	Args   []string
}

// The actions of the measures.
const (
	EndSessionAction   = hostchange.ActionSessionEnd
	BlockAddressAction = hostchange.ActionAddressBlock
	LockUserAction     = hostchange.ActionUserLock
	RemoveKeyAction    = hostchange.ActionUserRemoveKey
)

// EndSession ends the login session id of user that began at start.
func EndSession(user, id string, start time.Time) Measure {
	return Measure{EndSessionAction, hostchange.SessionEndArgs(user, id, start)}
}

// blockTime is hostchange.DefaultBlockTime as an argument.
const blockTime = "24h"

// BlockAddress blocks the address for a day.
func BlockAddress(address string) Measure {
	return Measure{BlockAddressAction, []string{address, blockTime}}
}

// LockUser locks the account.
func LockUser(user string) Measure { return Measure{LockUserAction, []string{user}} }

// RemoveKey removes the SSH key with the fingerprint from the account.
func RemoveKey(user, fingerprint string) Measure {
	return Measure{RemoveKeyAction, []string{user, fingerprint}}
}

// ApplyOrder is the place of an action among proposals that are applied together, the lowest first: a login ends after
// everything that would let it come back at once, the block of its address last before it.
func ApplyOrder(action string) int {
	switch action {
	case EndSessionAction:
		return 2
	case BlockAddressAction:
		return 1
	}
	return 0
}
