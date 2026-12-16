package control

import "time"

// ContainerLimitsCommand assesses the limits of the running containers of the stacks of the deploy service
// against the history of the last 24 hours, see ContainerStatsCommand for the history itself.
const ContainerLimitsCommand = "container.limits"

// ContainerLimitsResult answers ContainerLimitsCommand: the running containers that have a resource near its limit
// or no limit for memory or processes, ordered by stack and name; a container without either is not listed.
type ContainerLimitsResult struct {
	Containers []ContainerLimit `json:"containers"`
}

// ContainerLimit is one running container. Near lists the resources that run near their limit, Missing the ones
// without a limit, which are only memory and processes.
type ContainerLimit struct {
	Stack   string            `json:"stack"`
	Name    string            `json:"name"`
	Service string            `json:"service,omitempty"`
	Near    []LimitNear       `json:"near,omitempty"`
	Missing []LimitSuggestion `json:"missing,omitempty"`
}

// LimitNear is a resource near its limit: at 80 % of the limit or more for 10 minutes in a row within the last
// 24 hours, or, for processes, a refused process under the limit that is set now (Immediate). Resource is memory,
// processes or cpu. Peak and Limit are in bytes, a number of processes or percent of one core (100 is one core),
// Percent is Peak in percent of Limit, Last the last reading at 80 % or more and Hits the refused processes.
// Detail says it in words.
type LimitNear struct {
	Resource   string          `json:"resource"`
	Peak       float64         `json:"peak"`
	Limit      float64         `json:"limit"`
	Percent    float64         `json:"percent"`
	Hits       int64           `json:"hits,omitempty"`
	Last       time.Time       `json:"last"`
	Immediate  bool            `json:"immediate,omitempty"`
	Detail     string          `json:"detail"`
	Suggestion LimitSuggestion `json:"suggestion"`
}

// LimitSuggestion is a limit to set, from the history of up to 30 days: Value in the unit of LimitNear, Compose
// the line for the compose file and Text the sentence. Preliminary is set when less than 24 hours of history
// are behind it.
type LimitSuggestion struct {
	Resource    string  `json:"resource"`
	Value       float64 `json:"value"`
	Compose     string  `json:"compose"`
	Text        string  `json:"text"`
	Preliminary bool    `json:"preliminary,omitempty"`
}
