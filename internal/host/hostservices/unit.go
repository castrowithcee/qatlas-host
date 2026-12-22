package hostservices

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// maxUnitName is the longest unit name systemd accepts.
const maxUnitName = 255

// unitName holds the characters systemd allows in a unit name. The name never starts with a dash, so it cannot
// be taken for an option.
var unitName = regexp.MustCompile(`^[A-Za-z0-9:_.\\@][A-Za-z0-9:_.\\@-]*\.service$`)

// ValidUnit refuses anything but the full name of one service unit, such as "nginx.service". A template such as
// "getty@.service" is no unit that runs, and a name of another type such as "ssh.socket" is no service.
func ValidUnit(name string) error {
	switch {
	case len(name) > maxUnitName || !unitName.MatchString(name):
		return fmt.Errorf("%q is not the full name of a service: give it with .service, such as nginx.service", name)
	case strings.HasSuffix(name, "@.service"):
		return fmt.Errorf("%q is a template; name one instance of it", name)
	}
	return nil
}

// Show reads one service with the time of its last state change.
func (r Reader) Show(ctx context.Context, unit string) (Service, error) {
	if err := ValidUnit(unit); err != nil {
		return Service{}, err
	}
	p, err := r.Properties(ctx, unit, "LoadState", "ActiveState", "SubState", "UnitFileState", "Description", "StateChangeTimestamp", "Type")
	if err != nil {
		return Service{}, err
	}
	if p["LoadState"] == "not-found" || p["ActiveState"] == "" {
		return Service{}, fmt.Errorf("%s: %w", unit, ErrNotFound)
	}
	s := build(unit, loadedUnit{active: p["ActiveState"], sub: p["SubState"], description: p["Description"]}, p["UnitFileState"])
	s.Oneshot = p["Type"] == "oneshot"
	// shortcut: a timestamp that is not "@<seconds>" leaves Since zero, which shows as unknown.
	if sec, err := strconv.ParseInt(strings.TrimPrefix(p["StateChangeTimestamp"], "@"), 10, 64); err == nil && sec > 0 {
		s.Since = time.Unix(sec, 0).UTC()
	}
	return s, nil
}

// Properties reads the given properties of a service as systemd prints them. One that this version of systemd does not
// know is missing. An alias answers with the properties of the service it stands for, whose name is the property Id.
func (r Reader) Properties(ctx context.Context, unit string, names ...string) (map[string]string, error) {
	if err := ValidUnit(unit); err != nil {
		return nil, err
	}
	out, _, err := r.run(ctx, "systemctl", "show", "--no-pager", "--timestamp=unix", "--property="+strings.Join(names, ","), "--", unit)
	if err != nil {
		return nil, err
	}
	return parseProperties(string(out)), nil
}

func parseProperties(text string) map[string]string {
	p := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			p[k] = v
		}
	}
	return p
}

// anyUnit is the name of a unit of any type. One such as "-.mount" starts with a dash, so it only goes behind "--".
var anyUnit = regexp.MustCompile(`^[A-Za-z0-9:_.\\@-]+\.(service|socket|target|device|mount|automount|swap|timer|path|slice|scope)$`)

// UnitProperties reads the given properties of units of any type at once, each under every name the unit has. A unit
// systemd gave no answer for is missing.
func (r Reader) UnitProperties(ctx context.Context, units []string, names ...string) (map[string]map[string]string, error) {
	for _, u := range units {
		if len(u) > maxUnitName || !anyUnit.MatchString(u) {
			return nil, fmt.Errorf("%q is not the full name of a unit", u)
		}
	}
	out, _, err := r.run(ctx, append([]string{"systemctl", "show", "--no-pager", "--timestamp=unix",
		"--property=Id,Names," + strings.Join(names, ","), "--"}, units...)...)
	if err != nil {
		return nil, err
	}
	all := map[string]map[string]string{}
	for _, block := range strings.Split(string(out), "\n\n") {
		p := parseProperties(block)
		known, err := UnitNames(p["Names"])
		if err != nil {
			return nil, err
		}
		for _, name := range append(known, p["Id"]) {
			all[name] = p
		}
	}
	return all, nil
}

// UnitNames splits a property that lists units. systemd puts a name with a backslash in quotes and escapes it.
func UnitNames(value string) ([]string, error) {
	names := strings.Fields(value)
	for i, name := range names {
		if strings.HasPrefix(name, `"`) {
			plain, err := strconv.Unquote(name)
			if err != nil {
				return nil, fmt.Errorf("unreadable name of a unit %s", name)
			}
			names[i] = plain
		}
	}
	return names, nil
}

// Failed returns the services in the state failed, by name, each with the time of its failure when systemd
// tells it. A service that waits to restart after a crash is not listed: only the failed state counts here.
func (r Reader) Failed(ctx context.Context) ([]Service, error) {
	out, _, err := r.run(ctx, "systemctl", "list-units", "--type=service", "--state=failed", "--plain", "--no-legend", "--no-pager")
	if err != nil {
		return nil, err
	}
	var failed []Service
	for name, u := range parseUnits(out) {
		if u.active != "failed" || ValidUnit(name) != nil {
			continue
		}
		s := build(name, u, "")
		// A unit that vanished since the list, or whose time cannot be read, stays in the list without a time.
		if shown, err := r.Show(ctx, name); err == nil {
			s = shown
		}
		failed = append(failed, s)
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i].Unit < failed[j].Unit })
	return failed, nil
}
