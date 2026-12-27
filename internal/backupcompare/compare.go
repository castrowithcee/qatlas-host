package backupcompare

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// Level is how much a finding weighs. Neither level stops a restore.
type Level string

const (
	// LevelConflict is a possible conflict: something may not work on this server.
	LevelConflict Level = "possible-conflict"
	// LevelInfo is a note the admin should know.
	LevelInfo Level = "info"
)

// Origin tells whether a snapshot comes from this server.
type Origin string

const (
	OriginSame    Origin = "this-server"
	OriginOther   Origin = "other-server"
	OriginUnknown Origin = "unknown"
)

// Finding is one result of a rule. Text says in one sentence what could happen and what it rests on, Advice what a
// person can do. Rule is the stable name of the rule and Values the values that fill its text in order, so a screen
// can word it in another language.
type Finding struct {
	Rule   string   `json:"rule"`
	Topic  string   `json:"topic"`
	Level  Level    `json:"level"`
	Text   string   `json:"text"`
	Advice string   `json:"advice,omitempty"`
	Values []string `json:"values,omitempty"`
}

// Readable is what a snapshot tells without a description.
type Readable struct {
	// OriginID is hostdescription.OriginID of the machine ID of the snapshot, empty when it has none.
	OriginID string
	// RootlessEngines are the users of the rootless engines its record names.
	RootlessEngines []string
}

// Input is what is compared: the description of the snapshot, nil when it has none, what can be read from it
// anyway, and the description of this server (hostdescription.Host.Collect).
type Input struct {
	Old      *hostdescription.Description
	Readable Readable
	Here     hostdescription.Description
	// Problem is the error of Parse when the snapshot holds a file that is not usable as a description; Old is nil then.
	Problem error
}

// Report is the result. Described is false for a snapshot without a description: then Missing says what is missing
// and the findings and the plan rest on what Readable holds.
type Report struct {
	Described bool      `json:"described"`
	Origin    Origin    `json:"origin"`
	Missing   string    `json:"missing,omitempty"`
	Findings  []Finding `json:"findings"`
	// Fits is what matches, in short lines.
	Fits []string `json:"fits"`
	Plan []Part   `json:"plan"`
}

// Conflicts counts the findings of the level possible conflict.
func (r Report) Conflicts() int {
	n := 0
	for _, f := range r.Findings {
		if f.Level == LevelConflict {
			n++
		}
	}
	return n
}

const missingText = "This snapshot has no description of its server, so the needs, hardware, versions, accounts and ports cannot be compared. Only what the snapshot itself shows is."

// Compare compares the snapshot with this server and plans each part. It reads nothing and changes nothing.
func Compare(in Input) Report {
	r := Report{Described: in.Old != nil, Origin: originOf(in), Findings: []Finding{}, Fits: []string{}}
	c := &collector{}
	c.origin(r.Origin)
	if in.Old == nil {
		r.Missing = missingText
		switch {
		case errors.Is(in.Problem, ErrTooLarge):
			r.Missing = "The description in this snapshot is larger than the limit and is not used. " + missingText
		case errors.Is(in.Problem, ErrNewer):
			r.Missing = "The description in this snapshot comes from a newer release of Qatlas Host than this one and is not used. " + missingText
		case in.Problem != nil:
			r.Missing = "The description in this snapshot is damaged and is not used. " + missingText
		}
		c.rootless(in.Readable.RootlessEngines, in.Here)
	} else {
		runRules(c, *in.Old, in.Here)
	}
	r.Findings, r.Fits = append(r.Findings, c.findings...), append(r.Fits, c.fits...)
	r.Plan = buildPlan(in, r.Origin)
	return r
}

func originOf(in Input) Origin {
	id := in.Readable.OriginID
	if in.Old != nil && in.Old.System.OriginID != "" {
		id = in.Old.System.OriginID
	}
	switch {
	case id == "" || in.Here.System.OriginID == "":
		return OriginUnknown
	case id == in.Here.System.OriginID:
		return OriginSame
	}
	return OriginOther
}

// collector gathers the findings; foreign strings among the arguments are masked.
type collector struct {
	findings []Finding
	fits     []string
}

func (c *collector) add(level Level, rule, topic, advice, format string, args ...any) {
	args = masked(args)
	c.findings = append(c.findings, Finding{Rule: rule, Topic: topic, Level: level, Text: fmt.Sprintf(format, args...),
		Advice: advice, Values: values(args)})
}

func (c *collector) conflict(rule, topic, advice, format string, args ...any) {
	c.add(LevelConflict, rule, topic, advice, format, args...)
}

func (c *collector) info(rule, topic, advice, format string, args ...any) {
	c.add(LevelInfo, rule, topic, advice, format, args...)
}

func (c *collector) fit(format string, args ...any) {
	c.fits = append(c.fits, fmt.Sprintf(format, masked(args)...))
}

func (c *collector) origin(o Origin) {
	switch o {
	case OriginSame:
		c.info("origin-same", "origin", "", "The snapshot comes from this server, so parts of /etc can return to their old place.")
	case OriginOther:
		c.info("origin-other", "origin", "Take over what you need from the left-out parts by hand, or restore them into another folder.",
			"The snapshot comes from another server, so a restore to the old place leaves out the parts of /etc that belong to that server.")
	default:
		c.info("origin-unknown", "origin", "", "It is not known whether the snapshot comes from this server, so it counts as another server's.")
	}
}

func runRules(c *collector, old, here hostdescription.Description) {
	for _, rule := range []func(*collector, hostdescription.Description, hostdescription.Description){
		memoryRule, swapRule, cpuRule, stackRule, diskRule,
		systemRule, cpuFeatureRule, gpuRule, dockerRule, qhostRule,
		accountRule, groupRule, portRule, unavailableRule,
	} {
		rule(c, old, here)
	}
}
