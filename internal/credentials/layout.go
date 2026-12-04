package credentials

import "strings"

// ValuesDir is the folder of the stored values inside a state directory.
const ValuesDir = valuesDir

// IsLeftover reports whether name is the file of an interrupted write, which the next start sweeps.
func IsLeftover(name string) bool { return strings.HasPrefix(name, tmpPrefix) }
