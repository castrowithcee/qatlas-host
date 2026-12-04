package control

// StateCheckCommand reads the stored state of the service that answers and returns what this version refuses of it.
// It returns only file names, format numbers and the kind of finding, never file content.
const StateCheckCommand = "state.check"

// The kinds of a StateRefusal.
const (
	// StateRefusalFormat is a file whose format number this version does not read, or that has none.
	StateRefusalFormat = "format"
	// StateRefusalDamaged is a file that holds no JSON object.
	StateRefusalDamaged = "damaged"
	// StateRefusalUnreadable is a file that cannot be read; Reason is the error of the system.
	StateRefusalUnreadable = "unreadable"
	// StateRefusalOther is a refusal of another kind; Reason is its text.
	StateRefusalOther = "other"
)

// StateRefusal is one stored file that the service refuses. Found, Present, Field and Expected are set for
// StateRefusalFormat only.
type StateRefusal struct {
	File     string `json:"file,omitempty"`
	Kind     string `json:"kind"`
	Field    string `json:"field,omitempty"`
	Found    int    `json:"found,omitempty"`
	Present  bool   `json:"present,omitempty"`
	Expected int    `json:"expected,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// StateCheckResult answers StateCheckCommand; Refusals is empty when the state is fine.
type StateCheckResult struct {
	Refusals []StateRefusal `json:"refusals"`
}
