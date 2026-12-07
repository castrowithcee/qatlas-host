package ownunits

import "testing"

const at = "@"

func TestIs(t *testing.T) {
	for unit, want := range map[string]bool{
		"qhost.service": true, "qhost": true, "qhost-deploy.service": true, "qhost-deploy" + at + "demo.service": true,
		"qhost-hook.service": true, "qhost-hooks.service": false, "qhost-deploy-demo.service": false,
		"demo.service": false, "ssh.service": false,
	} {
		if got := Is(unit); got != want {
			t.Errorf("Is(%q) = %v, want %v", unit, got, want)
		}
	}
}
