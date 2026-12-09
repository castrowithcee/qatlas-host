package control

import "time"

// The names of the blocking tools in the column Tool of the ban list.
const (
	BanToolFail2ban = "fail2ban"
	BanToolCrowdSec = "crowdsec"
)

// The states of a blocking tool in SoftwareBansResult.Tools.
const (
	BanStateOK           = "ok"
	BanStateNotInstalled = "not-installed"
	BanStateNotRunning   = "not-running"
	// BanStateNoReadKey says that qhost has no read key the tool accepts, for example for a CrowdSec that qhost
	// does not lead.
	BanStateNoReadKey = "no-read-key"
	// BanStateVaultLocked says that the read key is in the vault of the host service, which is locked.
	BanStateVaultLocked = "vault-locked"
)

// SoftwareBan is one blocked address.
type SoftwareBan struct {
	Tool string `json:"tool"`
	// Jail is the jail of fail2ban, or for CrowdSec the scenario that made the decision, or cscli for one made by
	// hand.
	Jail string `json:"jail"`
	// Address is an IP address, or for CrowdSec also a range.
	Address string `json:"address"`
	// Since is the start of the ban; nil where the tool does not tell it, as CrowdSec does not.
	Since *time.Time `json:"since,omitempty"`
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
	// Skipped counts the jails, lines and decisions of the tools that could not be read.
	Skipped int `json:"skipped"`
	// Truncated says that the list ends early and is not complete.
	Truncated bool `json:"truncated"`
}
