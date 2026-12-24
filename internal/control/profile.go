package control

import "time"

// ProfileCompareCommand reads how the host differs from the wanted state of its assigned profiles, as the host service
// compared them without root.
const ProfileCompareCommand = "profile.compare"

// ProfileCompareArgs are the arguments of ProfileCompareCommand. Refresh compares now instead of answering the last
// comparison.
type ProfileCompareArgs struct {
	Refresh bool `json:"refresh,omitempty"`
}

// ProfileStep is one change that brings the host to the wanted state: an action of the host changes and its arguments.
type ProfileStep struct {
	Action string   `json:"action"`
	Args   []string `json:"args"`
	// Keys and Password are the input of the action that a person confirms or enters, never a password itself.
	Keys     []string `json:"keys,omitempty"`
	Password bool     `json:"password,omitempty"`
	// Port is what a person must know before the step closes a port.
	Port *ProfilePort `json:"port,omitempty"`
}

// ProfilePort is what is known of an open port: its reason in the firewall, the programs that listen on it, and whether
// Docker publishes it for a container.
type ProfilePort struct {
	Reason    string   `json:"reason,omitempty"`
	Listening []string `json:"listening,omitempty"`
	Docker    bool     `json:"docker,omitempty"`
}

// ProfileDrift is the comparison of one building block; Status is one of the statuses of package profile. Steps is
// empty where nothing differs or qhost has no change for the difference.
type ProfileDrift struct {
	Block   string        `json:"block"`
	Layer   string        `json:"layer"`
	Status  string        `json:"status"`
	Message string        `json:"message"`
	Steps   []ProfileStep `json:"steps"`
}

// ProfileCompareResult answers ProfileCompareCommand. Blocks is empty on a host without an assigned profile. Problem
// says why the profiles could not be merged, empty when they could.
type ProfileCompareResult struct {
	Compared time.Time      `json:"compared"`
	Blocks   []ProfileDrift `json:"blocks"`
	Problem  string         `json:"problem,omitempty"`
}
