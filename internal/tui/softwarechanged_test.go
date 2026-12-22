package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// changedReport is the report of a change refused because a file was changed by hand.
func changedReport(uncommitted bool) string {
	b, _ := json.Marshal(map[string]any{"result": hostchange.ResultRefused, "error": "refused; run qhost source commit",
		"changed_files": []hostchange.FileChange{{Path: "/etc/demo/demo.conf", Version: strings.Repeat("a", 32),
			Uncommitted: uncommitted, Diff: []string{"-mine = 1", "+theirs = 2"}}}})
	return string(b)
}

const replaceDemo = "--replace-changed=" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + ":/etc/demo/demo.conf"

func TestChangedByHandAsksBeforeReplacing(t *testing.T) {
	m, f := softwareModel(t, i18n.English, wideWidth, 40)
	f.reports = func(argv []string) string {
		if slices.Contains(argv, replaceDemo) {
			return appliedReport(hostchange.ActionRecipeConfigure)
		}
		return changedReport(false)
	}
	secret := []byte(`{"auth-key":"demo-value"}`)
	a := hostAsk{id: hostchange.ActionRecipeConfigure, args: []string{"tailscale"}, secret: secret,
		apply: []string{"software", "configure", "tailscale", "--secrets-stdin", "--confirm", "--output", "json"}}
	drain(m, m.runHostChange(a))
	view := m.render()
	for _, want := range []string{"/etc/demo/demo.conf", "-mine = 1", "+theirs = 2", "replace"} {
		if !strings.Contains(view, want) {
			t.Fatalf("the question lacks %q:\n%s", want, view)
		}
	}
	pause(m)
	send(m, "enter")
	if len(f.bgs) != 1 || m.modal != nil {
		t.Fatalf("enter must cancel: %d runs:\n%s", len(f.bgs), m.render())
	}

	drain(m, m.runHostChange(hostAsk{id: a.id, args: a.args, secret: []byte(`{"auth-key":"demo-value"}`), apply: a.apply}))
	pause(m)
	send(m, "y")
	last := f.bgs[len(f.bgs)-1]
	if !slices.Contains(last.Args, replaceDemo) {
		t.Fatalf("the second run lacks the option: %v", last.Args)
	}
	if got := string(f.stdins[len(f.stdins)-1]); !strings.Contains(got, "demo-value") {
		t.Fatalf("the second run lost the secret: %q", got)
	}
}

func TestUncommittedChangeByHandOffersNoReplace(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m, f := softwareModel(t, lang, wideWidth, 40)
		f.report = changedReport(true)
		drain(m, m.runHostChange(hostAsk{id: hostchange.ActionRecipeRemove, args: []string{"tailscale"}}))
		view := m.render()
		if !strings.Contains(view, "/etc/demo/demo.conf") || strings.Contains(view, "qhost source") || m.modal == nil || m.modal.yes != nil {
			t.Fatalf("%s: %s", lang, view)
		}
		runs := len(f.execs)
		pause(m)
		send(m, "y")
		if len(f.execs) != runs {
			t.Fatalf("%s: y ran something", lang)
		}
	}
}
