package control

import "time"

// BanToolFail2ban is the name of fail2ban in the column Tool of the ban list.
const BanToolFail2ban = "fail2ban"

// The states of a blocking tool in SoftwareBansResult.Tools.
const (
	BanStateOK           = "ok"
	BanStateNotInstalled = "not-installed"
	BanStateNotRunning   = "not-running"
)

// SoftwareBan is one blocked address.
type SoftwareBan struct {
	Tool    string    `json:"tool"`
	Jail    string    `json:"jail"`
	Address string    `json:"address"`
	Since   time.Time `json:"since"`
	// Until is the end of the ban; nil for a ban without an end.
	Until *time.Time `json:"until,omitempty"`
}

// SoftwareBanTool is what the host service could read of one blocking tool.
type SoftwareBanTool struct {
	Tool  string `json:"tool"`
	State string `json:"state"`
}

// SoftwareBansResult answers HostSoftwareBansCommand: one entry in Tools for each blocking tool and all their
// bans in Bans, ordered by tool, jail and address.
type SoftwareBansResult struct {
	Tools []SoftwareBanTool `json:"tools"`
	Bans  []SoftwareBan     `json:"bans"`
	// Skipped counts the jails and lines of a tool that could not be read.
	Skipped int `json:"skipped"`
	// Truncated says that the list ends early and is not complete.
	Truncated bool `json:"truncated"`
}
