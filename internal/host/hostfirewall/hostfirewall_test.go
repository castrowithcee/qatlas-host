package hostfirewall

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUFWEnabledFollowsItsConfigurationAndItsUnit(t *testing.T) {
	unit := func(active, file, inactiveSince string) string {
		return "ActiveState=" + active + "\nUnitFileState=" + file + "\nInactiveEnterTimestampMonotonic=" + inactiveSince + "\n"
	}
	for name, tc := range map[string]struct {
		conf, active, show string
		want               bool
	}{
		"the unit runs":                            {"ENABLED=yes\n", "active", unit("active", "enabled", "0"), true},
		"turned on by hand, the unit never ran":    {"ENABLED=yes\n", "inactive", unit("inactive", "enabled", "0"), true},
		"the unit was stopped":                     {"ENABLED=yes\n", "inactive", unit("inactive", "enabled", "81273645"), false},
		"the unit failed":                          {"ENABLED=yes\n", "failed", unit("failed", "enabled", "81273645"), false},
		"the unit does not start at boot":          {"ENABLED=yes\n", "inactive", unit("inactive", "disabled", "0"), false},
		"systemd does not answer":                  {"ENABLED=yes\n", "", "", false},
		"turned off while the unit runs":           {"ENABLED=no\n", "active", unit("active", "enabled", "0"), false},
		"turned off and the unit never ran":        {"ENABLED=no\n", "inactive", unit("inactive", "enabled", "0"), false},
		"no setting, and the unit has not run yet": {"LOGLEVEL=low\n", "inactive", unit("inactive", "enabled", "0"), false},
	} {
		t.Run(name, func(t *testing.T) {
			env := Env{
				FS: fstest.MapFS{"etc/ufw/ufw.conf": {Data: []byte("# comment\n" + tc.conf)}},
				Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
					switch {
					case name == "systemctl" && strings.Join(args, " ") == "is-active ufw" && tc.active == "active":
						return []byte("active\n"), nil
					case name == "systemctl" && args[0] == "show" && args[len(args)-1] == "ufw" && tc.show != "":
						return []byte(tc.show), nil
					}
					return []byte(tc.active + "\n"), errors.New("exit status 3")
				},
			}
			if got := UFWEnabled(context.Background(), env); got != tc.want {
				t.Errorf("UFWEnabled = %v, want %v", got, tc.want)
			}
		})
	}
}
