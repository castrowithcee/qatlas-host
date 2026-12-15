package assess

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestBansOfAnOlderSetupDoNotGrow(t *testing.T) {
	w := newWorld()
	if c := w.run().check("ban-growth"); c.State != StateOK {
		t.Errorf("a fail2ban without a file of qhost is none of its business: %+v", c)
	}
	w.files["etc/fail2ban/jail.d/qhost.local"] = &fstest.MapFile{Data: []byte("[sshd]\nbantime = 1h\n")}
	if f := w.run().finding("bans.fixed:fail2ban"); f.Urgency != Note || f.Fix != nil {
		t.Errorf("without the state there is nothing to save: %+v", f)
	}
	state := `{"format":1,"recipes":{"fail2ban":{"origin":"installed","settings":{"sshd":"on","bantime":"1h","ignoreip":"192.0.2.1 192.0.2.2"}}}}`
	w.files["etc/qhost/recipes.json"] = &fstest.MapFile{Data: []byte(state)}
	f := w.run().finding("bans.fixed:fail2ban")
	if f.Fix == nil || f.Fix.Action != hostchange.ActionRecipeConfigure ||
		!slices.Equal(f.Fix.Args, []string{"fail2ban", "bantime=1h", "ignoreip=192.0.2.1 192.0.2.2", "sshd=on"}) {
		t.Errorf("%+v", f)
	}
	w.files["etc/qhost/recipes.json"] = &fstest.MapFile{Data: []byte(strings.Replace(state, `"1h"`, `"5w"`, 1))}
	if f := w.run().finding("bans.fixed:fail2ban"); f.ID == "" || f.Fix != nil {
		t.Errorf("a block longer than the default longest needs a person: %+v", f)
	}
	for _, chosen := range []string{"true", "false"} {
		w.files["etc/fail2ban/jail.d/qhost.local"] = &fstest.MapFile{Data: []byte("[sshd]\nbantime.increment = " + chosen + "\n")}
		if r := w.run(); len(r.Findings) != 0 {
			t.Errorf("increment %s is a choice: %v", chosen, ids(r.Findings))
		}
	}
	w.active["crowdsec"] = true
	w.files["etc/crowdsec/config.yaml.local"] = &fstest.MapFile{}
	if f := w.run().finding("bans.fixed:crowdsec"); f.ID == "" {
		t.Error("a CrowdSec without the profile of qhost is not named")
	}
	w.files["etc/crowdsec/profiles.yaml.local"] = &fstest.MapFile{Data: []byte("name: qhost_ip_remediation\n")}
	if r := w.run(); len(r.Findings) != 0 {
		t.Errorf("%v", ids(r.Findings))
	}
}

func TestManyBansAndALargeDatabase(t *testing.T) {
	w := newWorld()
	reads := 0
	n := manyBans - 1
	env := w.env()
	env.Bans = func(context.Context) (int, error) { reads++; return n, nil }
	w.files["var/lib/fail2ban/fail2ban.sqlite3"] = &fstest.MapFile{Data: make([]byte, 1024)}
	if r := Run(context.Background(), env); len(r.Findings) != 0 || reads != 1 {
		t.Errorf("%v after %d reads", ids(r.Findings), reads)
	}
	n = manyBans
	w.files["var/lib/fail2ban/fail2ban.sqlite3"] = &fstest.MapFile{Data: make([]byte, largeDatabase+1)}
	r := Run(context.Background(), env)
	if !slices.Equal(ids(r.Findings), []string{"bans.database:fail2ban", "bans.many"}) || r.check("ban-tool").State != StateOK {
		t.Errorf("%v", ids(r.Findings))
	}
	w.active["fail2ban"] = false
	if c := Run(context.Background(), env).check("ban-growth"); c.State != StateNotSetUp {
		t.Errorf("%+v", c)
	}
}
