package control

import "time"

// OutsideStopInfo tells which containers of a stack were stopped or removed outside qhost and since when; who did it is
// not known. With Whole nothing of the stack is left running and it gets no runs until it is started; else the rest is
// monitored as always. A start, through qhost or outside it, ends the mark. Since is the time of the latest stop.
type OutsideStopInfo struct {
	Since      time.Time              `json:"since"`
	Whole      bool                   `json:"whole,omitempty"`
	Containers []OutsideContainerInfo `json:"containers"`
}

// OutsideContainerInfo is one of the containers. Name is empty for one that only its service is known of; Removed says it no
// longer exists, so a start of the container alone cannot bring it back.
type OutsideContainerInfo struct {
	Service string    `json:"service,omitempty"`
	Name    string    `json:"name,omitempty"`
	Removed bool      `json:"removed,omitempty"`
	Since   time.Time `json:"since"`
}

// AsAWhole tells whether the whole stack was stopped outside qhost.
func (o *OutsideStopInfo) AsAWhole() bool { return o != nil && o.Whole }
