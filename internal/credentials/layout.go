package credentials

import (
	"errors"
	"strings"
)

// ValuesDir is the folder of the stored values inside a state directory.
const ValuesDir = valuesDir

// ErrLocked means the credentials are in a vault that stays locked until a person opens it.
var ErrLocked = errors.New("vault locked: the credentials stay unreadable until a person opens the vault with the passphrase or the recovery key")

// IsLeftover reports whether name is the file of an interrupted write, which the next start sweeps.
func IsLeftover(name string) bool { return strings.HasPrefix(name, tmpPrefix) }
