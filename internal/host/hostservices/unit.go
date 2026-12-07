package hostservices

import (
	"context"
	"fmt"
	"regexp"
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
	out, _, err := r.run(ctx, "systemctl", "show", "--no-pager", "--timestamp=unix",
		"--property=LoadState,ActiveState,SubState,UnitFileState,Description,StateChangeTimestamp,Type", "--", unit)
	if err != nil {
		return Service{}, err
	}
	p := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			p[k] = v
		}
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
