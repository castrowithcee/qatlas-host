package control

// HostCountermeasure is a proposal that qhost made by itself for an open suspicion of a break-in: its ID, the action of
// the host administration with its arguments, the state of the proposal and, for a closed one, its note.
type HostCountermeasure struct {
	ID      string   `json:"id"`
	Action  string   `json:"action"`
	Args    []string `json:"args,omitempty"`
	State   string   `json:"state"`
	Message string   `json:"message,omitempty"`
}

// HostCountermeasureGap is a countermeasure that is not proposed: its action and, as one of the Gap constants, why.
type HostCountermeasureGap struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// Why a countermeasure is not proposed.
const (
	// GapNoSession says that no session of the login is open or that it could not be told.
	GapNoSession = "no-session"
	// GapNoBlockingTool says that neither fail2ban nor CrowdSec is installed, GapBlockingToolOff that none of them runs.
	GapNoBlockingTool  = "no-blocking-tool"
	GapBlockingToolOff = "blocking-tool-off"
	// GapLastAdmin says that nobody with administrator rights could log in afterwards.
	GapLastAdmin = "last-admin"
	// GapLimit says that as many proposals of qhost are open as may be, GapMoreKeys that more keys are new than it proposes
	// to remove.
	GapLimit    = "limit"
	GapMoreKeys = "more-keys"
	// GapNotPossible says that the action does not take the account, session or address.
	GapNotPossible = "not-possible"
)
