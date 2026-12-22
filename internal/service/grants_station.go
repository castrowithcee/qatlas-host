package service

import (
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/grants"
)

// known is what the grants are held against, read at every question.
func (g *grantService) known() grants.Known {
	return grants.Known{Stack: g.stackKnown, User: g.nameOf, Station: g.station}
}

// stationGrant returns the grant a asks for a control station. The key is the one a person read on the control station; a
// refusal never names the one this host holds, which could have been swapped.
func (g *grantService) stationGrant(a control.GrantAddArgs, now time.Time) (control.Grant, error) {
	switch {
	case a.User != "":
		return control.Grant{}, control.NewError(control.CodeInvalid, "a grant is for one user or for one control station")
	case !control.ValidStationID(a.Station):
		return control.Grant{}, control.NewError(control.CodeInvalid, "the id of the control station is not valid")
	case !grants.ValidKey(a.Key):
		return control.Grant{}, control.NewError(control.CodeInvalid, "a grant of a control station needs the SHA256 fingerprint of its key, as the control station shows it")
	case a.AllStacks && (a.Action != "" || a.Stack != ""):
		return control.Grant{}, control.NewError(control.CodeInvalid, "a grant for all stacks names no action and no stack")
	case a.AllStacks && !g.rootless:
		return control.Grant{}, control.NewError(control.CodeInvalid,
			"for all stacks of the system engine the host has the permission group "+control.StationGroupStacks+": 'sudo qhost control permission add'")
	}
	if a.AllStacks {
		if err := checkExpires(a.Expires, now); err != nil {
			return control.Grant{}, err
		}
	} else if err := g.checkShape(a.Action, a.Stack, a.Expires, now); err != nil {
		return control.Grant{}, err
	}
	key, coupling := g.station(a.Station)
	switch key {
	case a.Key:
	case "":
		return control.Grant{}, control.NewError(control.CodeNoSuchStation, "no single control station of the role propose has this id")
	default:
		return control.Grant{}, control.NewError(control.CodeStationKey,
			"this host holds another key of the control station; read the fingerprint again on the control station itself, and remove and invite it again if it still differs")
	}
	return control.Grant{Station: a.Station, Key: a.Key, Coupling: coupling, AllStacks: a.AllStacks, Action: a.Action, Stack: a.Stack}, nil
}

// heldBy returns the grants of the control station that hold for the key and the coupling; a file that cannot be read holds
// none. One for all stacks counts for a rootless engine only.
func (g *grantService) heldBy(station, key, coupling string) []control.Grant {
	list, err := g.store.List()
	if err != nil {
		g.log.Warn("the grants file cannot be read; no grant counts", "error", printable(err.Error()))
		return nil
	}
	known := g.known()
	known.Station = func(string) (string, string) { return key, coupling }
	var held []control.Grant
	for _, x := range list {
		if x.Station == station && (g.rootless || !x.AllStacks) && grants.Invalid(x, g.now(), known) == "" {
			held = append(held, x)
		}
	}
	return held
}

// hasStations reports whether a control station has a grant.
func (g *grantService) hasStations() bool {
	list, _ := g.store.List()
	return slices.ContainsFunc(list, func(x control.Grant) bool { return x.Station != "" })
}

// endStations removes every grant of a control station that gone reports, so one that gets the same id later has none.
func (g *grantService) endStations(gone func(control.Grant) bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	list, err := g.store.RemoveStations(gone)
	for _, x := range list {
		g.log.Info("grant of a removed control station ended", "id", x.ID, "station", x.Station)
	}
	return err
}

// ofUser reports whether the grant is one of the user; that of a control station names no user, which is not root.
func ofUser(g control.Grant, uid uint32) bool { return g.Station == "" && g.UID == uid }

// holder names who has the grant, for a person.
func holder(g control.Grant) string {
	if g.Station != "" {
		return "control station " + g.Station
	}
	return g.User
}
