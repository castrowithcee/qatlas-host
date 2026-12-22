package hostwatch

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestAnOrderNamesOneKnownChange(t *testing.T) {
	const number = "0123456789abcdef0123456789abcdef"
	for _, c := range []struct {
		a      control.ControlOrderArgs
		action string
		args   []string
	}{
		{control.ControlOrderArgs{RestartService: "nginx.service", Number: number}, "service.restart", []string{"nginx.service"}},
		{control.ControlOrderArgs{Updates: control.OrderUpdatesAll, Number: number}, "packages.upgrade", nil},
		{control.ControlOrderArgs{Updates: control.OrderUpdatesSecurity, Number: number}, "packages.upgrade-security", nil},
		{control.ControlOrderArgs{Updates: control.OrderUpdatesRefresh, Number: number}, "packages.refresh", nil},
		{control.ControlOrderArgs{Recipe: "restic", Number: number}, "recipe.install", []string{"restic"}},
		{control.ControlOrderArgs{Recipe: "caddy", Settings: []string{"acme-email="}, Configure: true, Number: number}, "recipe.configure", []string{"caddy", "acme-email="}},
		{control.ControlOrderArgs{Recipe: "netbird", Settings: []string{"--enable-deploy"}, Number: number}, "", nil},
		{control.ControlOrderArgs{Updates: control.OrderUpdatesAll, Configure: true, Number: number}, "", nil},
		{control.ControlOrderArgs{Number: number}, "", nil},
		{control.ControlOrderArgs{Recipe: "restic", Updates: control.OrderUpdatesAll, Number: number}, "", nil},
		{control.ControlOrderArgs{Updates: "reboot", Number: number}, "", nil},
		{control.ControlOrderArgs{Recipe: "--option", Number: number}, "", nil},
		{control.ControlOrderArgs{RestartService: "nginx", Number: number}, "", nil},
		{control.ControlOrderArgs{Recipe: "restic", Number: "1"}, "", nil},
	} {
		action, args, err := orderOf(c.a)
		if action != c.action || !slices.Equal(args, c.args) || (err == nil) != (c.action != "") {
			t.Errorf("%+v: %s %q, %v", c.a, action, args, err)
		}
	}
}
