package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// chooseRecipe are the keys that open the form of the recipes and choose name, with configure its settings.
func chooseRecipe(name string, configure bool) []string {
	out := []string{"p"}
	for _, n := range recipes.Default().Names() {
		if n == name {
			break
		}
		if install, settings := recipes.Elsewhere(n); install || settings {
			out = append(out, "pick:next")
		}
	}
	if configure {
		out = append(out, "down", "pick:next")
	}
	return out
}

func ranArgs(f *fakeRoot) []string {
	if len(f.execs) != 1 {
		return nil
	}
	return f.execs[0].Args[2:]
}

func TestControlUpdatesAndRecipesRunDirectlyWherePermitted(t *testing.T) {
	mail := "-ops" + string('@') + "example.org"
	tail := []string{"--host=web.example.org", "--confirm", "--output", "json"}
	for name, c := range map[string]struct{ keys, ran, shows []string }{
		"all":      {keys("I", "ctrl+s"), []string{"updates"}, []string{"Install all available updates on web.example.org now?", "The host is not restarted"}},
		"security": {keys("I", "pick:next", "ctrl+s"), []string{"updates", "--security"}, []string{"Install the security updates"}},
		"refresh":  {keys("I", "pick:next", "pick:next", "ctrl+s"), []string{"updates", "--refresh"}, []string{"Refresh the package list"}},
		"tool":     {seq(chooseRecipe("tmux", false), keys("ctrl+s")), []string{"recipe", "tmux"}, []string{"Install the recipe tmux"}},
		"defaults": {seq(chooseRecipe("caddy", false), keys("ctrl+s", "ctrl+s")), []string{"recipe", "caddy"},
			[]string{"Every setting not named here takes its default", "It needs 80/tcp, 443/tcp open on the host. No port is opened."}},
		"set": {seq(chooseRecipe("caddy", false), keys("ctrl+s"), typed(mail), keys("ctrl+s")), []string{"recipe", "caddy", "acme-email=" + mail}, []string{"acme-email: " + mail}},
		"configure": {seq(chooseRecipe("caddy", true), keys("ctrl+s", "ctrl+s")), []string{"recipe", "caddy", "acme-email=", "--configure"},
			[]string{"acme-email: empty", "These values replace every setting on the host"}},
	} {
		h := demoAllPermHosts()
		m, f := directModel(t, i18n.English, h, wideWidth, 80)
		send(m, c.keys...)
		containsDialog(t, m, append(c.shows, "It runs directly on web.example.org")...)
		if len(f.execs) != 0 {
			t.Fatalf("%s ran before the answer: %v", name, f.execs)
		}
		f.report = `{"run":"direct","state":"done"}`
		send(m, "y")
		if want := slices.Concat([]string{"control", "propose"}, c.ran, tail); !slices.Equal(ranArgs(f), want) || len(h.proposed) != 0 {
			t.Errorf("%s: ran %v, want %v, proposed %v", name, f.execs, want, h.proposed)
		}
	}
}

func TestControlRecipeOutsideTheListStaysAProposal(t *testing.T) {
	h := demoAllPermHosts()
	m, f := directModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(chooseRecipe("fail2ban", true), keys("ctrl+s"))...)
	containsFlat(t, m, "It becomes a proposal.", "does not know what is set for fail2ban")
	send(m, "ctrl+s")
	containsDialog(t, m, "Propose to web.example.org to set up the recipe fail2ban?", "These values replace every setting")
	send(m, "y")
	if len(f.execs) != 0 || len(h.proposed) != 1 {
		t.Fatalf("ran %v, proposed %v", f.execs, h.proposed)
	}
	got := h.proposed[0]
	if !got.Configure || len(got.Settings) != len(recipes.ElsewhereFields("fail2ban", true)) || recipes.CheckElsewhereSettings("fail2ban", got.Settings, true) != nil {
		t.Errorf("proposed %+v", got)
	}
}

func TestControlPermissionThatCameLateRunsNothing(t *testing.T) {
	for name, k := range map[string][]string{"updates": keys("I"), "tool": chooseRecipe("tmux", false), "settings": seq(chooseRecipe("caddy", true), keys("ctrl+s"))} {
		h := demoAllPermHosts()
		all := h.perms
		h.perms = control.StationPermissionsResult{}
		m, f := directModel(t, i18n.English, h, wideWidth, 80)
		send(m, k...)
		h.perms = all
		drain(m, m.ctl.Reload())
		send(m, "ctrl+s")
		containsDialog(t, m, "Propose to web.example.org")
		send(m, "y")
		if len(f.execs) != 0 || len(h.proposed) != 1 {
			t.Errorf("%s: ran %v, proposed %v", name, f.execs, h.proposed)
		}
	}
}

func TestControlSecurityUpdatesAloneAreNeverProposed(t *testing.T) {
	h := demoProposeHosts()
	m := proposeModel(t, i18n.English, h, wideWidth, 80)
	send(m, "I")
	containsFlat(t, m, "Security updates alone are not offered")
	if got := m.set.form.ctl.Fields[0].Choices; len(got) != 2 || got[0].ID != "all" || got[1].ID != "refresh" {
		t.Fatalf("offered %+v", got)
	}
	send(m, "pick:next", "ctrl+s", "y")
	if len(h.proposed) != 1 || !h.proposed[0].Refresh || h.proposed[0].Updates {
		t.Fatalf("sent %+v", h.proposed)
	}
	all := demoAllPermHosts()
	m, f := directModel(t, i18n.English, all, wideWidth, 80)
	send(m, "I", "pick:next", "ctrl+s")
	f.runErr, f.stderr = errors.New("exit status 1"), "nothing was sent"
	send(m, "y")
	if len(all.proposed) != 0 || len(f.execs) != 1 {
		t.Fatalf("ran %v, proposed %v", f.execs, all.proposed)
	}
	contains(t, m, "The action could not be run.")
}

func TestControlRecipeWithASecretIsRefusedInTheFormAndShowsNoSecretField(t *testing.T) {
	h := demoAllPermHosts()
	refused, _ := directModel(t, i18n.English, h, wideWidth, 80)
	send(refused, seq(chooseRecipe("crowdsec", false), keys("ctrl+s"))...)
	containsFlat(t, refused, "needs or makes a secret")
	m, f := directModel(t, i18n.English, h, wideWidth, 80)
	send(m, seq(chooseRecipe("netbird", true), keys("ctrl+s"))...)
	containsFlat(t, m, "Settings of a recipe", "api.netbird.io")
	for _, field := range m.set.form.ctl.Fields {
		if field.ID == "setup-key" {
			t.Error("the form shows a secret field")
		}
	}
	if len(f.execs)+len(h.proposed) != 0 {
		t.Fatal("something was sent")
	}
}

func TestControlDirectOutcomeShowsReasonPortsAndRestart(t *testing.T) {
	const ports = `"ports":["80/tcp","443/tcp"]`
	for report, c := range map[string]struct{ has, lacks string }{
		`{"run":"direct","state":"failed","reason":"changed-by-hand",` + ports + `}`: {"was changed by hand on the host", "No port was opened"},
		`{"run":"direct","state":"failed","reason":"refused"}`:                       {"A rule or the state of the host refuses it", "The list shows"},
		`{"run":"direct","state":"done","reason":"nothing-to-do"}`:                   {"There was nothing to do.", "restart"},
		`{"run":"direct","state":"done",` + ports + `}`:                              {"It needs 80/tcp, 443/tcp open on the host. No port was opened", "restart"},
		`{"run":"direct","state":"done","restart_needed":true}`:                      {"The host needed a restart afterwards", "port"},
		`{"run":"direct","state":"failed","reason":"/srv/secret-path"}`:              {"Why it failed is shown on that host only.", "secret-path"},
	} {
		m, f := directModel(t, i18n.English, demoPermHosts(), wideWidth, 80)
		askRestart(m)
		f.report = report
		send(m, "y")
		containsDialog(t, m, c.has)
		if dialog := dialogText(m); strings.Contains(dialog, c.lacks) {
			t.Errorf("%s shows %q:\n%s", report, c.lacks, dialog)
		}
	}
}
