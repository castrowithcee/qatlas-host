package stationrun

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
)

// The properties that tell what a restart does beyond the service itself.
var (
	// systemActions name what systemd does with the whole host when a unit ends, fails or starts too often.
	systemActions = []string{"SuccessAction", "FailureAction", "StartLimitAction", "JobTimeoutAction"}
	// startRelations name the units that systemd starts before or with a unit unless they run.
	startRelations = []string{"Requires", "Requisite", "Wants", "BindsTo", "Upholds"}
	// endRelations name the units that systemd starts when a unit ends or fails.
	endRelations = []string{"OnSuccess", "OnFailure"}
	// stopRelations name the units that systemd stops or restarts along with a unit.
	stopRelations = []string{"PropagatesStopTo", "RequiredBy", "RequisiteOf", "BoundBy", "ConsistsOf"}
	// conflictRelations name the units that systemd stops when it starts a unit.
	conflictRelations = []string{"Conflicts", "ConflictedBy"}

	reachProperties = slices.Concat([]string{"Names", "LoadState", "ActiveState", "SubState", "ConditionResult", "ConditionTimestamp"},
		systemActions, startRelations, endRelations, stopRelations, conflictRelations)
	// namedRelations are those in which no protected unit may stand for the service itself, whatever its state.
	namedRelations = slices.Concat(startRelations, endRelations, stopRelations, []string{"Conflicts"})
)

// maxReached bounds the units that are looked at for one restart.
const maxReached = 2000

// reached is a unit that a restart reaches. stops says that systemd stops or restarts it if it runs, else it starts it
// unless it runs.
type reached struct {
	unit  string
	stops bool
}

// checkReach returns an error unless it is certain that a restart of the service id, whose properties are p, leaves
// every protected unit and the host itself alone, also over the units between them.
func checkReach(ctx context.Context, rd hostservices.Reader, id string, p map[string]string) error {
	if err := checkActions(id, p); err != nil {
		return err
	}
	for _, name := range namedRelations {
		units, err := hostservices.UnitNames(p[name])
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(units, isProtected); i >= 0 {
			return fmt.Errorf("%s: %s names the protected unit %s", id, name, units[i])
		}
	}
	next, err := follow(p, true, true)
	if err != nil {
		return err
	}
	known := map[string]map[string]string{id: p}
	seen := map[reached]bool{{id, true}: true, {id, false}: true}
	for len(next) > 0 {
		level := slices.DeleteFunc(next, func(r reached) bool { was := seen[r]; seen[r] = true; return was })
		if len(seen) > maxReached {
			return errors.New("the restart reaches too many units")
		}
		if err := load(ctx, rd, level, known); err != nil {
			return err
		}
		next = nil
		for _, r := range level {
			more, err := r.check(known[r.unit])
			if err != nil {
				return err
			}
			next = append(next, more...)
		}
	}
	return nil
}

// load adds the properties of the units of level to known.
func load(ctx context.Context, rd hostservices.Reader, level []reached, known map[string]map[string]string) error {
	var ask []string
	for _, r := range level {
		if known[r.unit] == nil && !slices.Contains(ask, r.unit) {
			ask = append(ask, r.unit)
		}
	}
	if len(ask) == 0 {
		return nil
	}
	got, err := rd.UnitProperties(ctx, ask, reachProperties...)
	maps.Copy(known, got)
	return err
}

// check returns an error if the restart changes the unit and the unit is protected or acts on the host, else what
// it reaches further.
func (r reached) check(p map[string]string) ([]reached, error) {
	state := p["ActiveState"]
	if state == "" || p["LoadState"] == "" {
		return nil, fmt.Errorf("the state of %s is unknown", r.unit)
	}
	down := slices.Contains([]string{"inactive", "failed", "maintenance"}, state)
	runs := true
	switch {
	case r.stops && down, !r.stops && p["LoadState"] != "loaded":
		return nil, nil
	case !r.stops && !down && state != "deactivating":
		// It runs already and stays as it is, but systemd still starts what it needs and stops what it conflicts with.
		return follow(p, false, false)
	case !r.stops:
		runs = !skipped(p)
	}
	names, err := hostservices.UnitNames(p["Names"])
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(append(names, r.unit), isProtected) {
		return nil, fmt.Errorf("the restart reaches the protected unit %s", r.unit)
	}
	if runs {
		if err := checkActions(r.unit, p); err != nil {
			return nil, err
		}
	}
	return follow(p, r.stops, runs)
}

// skipped reports whether systemd skipped the last start of a unit because its condition did not hold, as it does with
// many units of the boot on most hosts. A condition that was never checked says "no" too, but has no time.
func skipped(p map[string]string) bool {
	at := p["ConditionTimestamp"]
	return p["ConditionResult"] == "no" && strings.HasPrefix(at, "@") && at != "@0"
}

// follow returns the units that the start of a unit with the properties p reaches; stops adds those that go down with
// it and runs those that start when it ends.
func follow(p map[string]string, stops, runs bool) ([]reached, error) {
	var out []reached
	add := func(stops bool, relations []string) error {
		for _, name := range relations {
			units, err := hostservices.UnitNames(p[name])
			if err != nil {
				return err
			}
			for _, u := range units {
				out = append(out, reached{u, stops})
			}
		}
		return nil
	}
	err := errors.Join(add(false, startRelations), add(true, conflictRelations))
	if stops {
		err = errors.Join(err, add(true, stopRelations))
	}
	if runs {
		err = errors.Join(err, add(false, endRelations))
	}
	return out, err
}

func checkActions(unit string, p map[string]string) error {
	for _, name := range systemActions {
		if v := p[name]; v != "" && v != "none" {
			return fmt.Errorf("%s of %s is %s", name, unit, v)
		}
	}
	return nil
}
