package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

const inexactReport = `{"journal_id":"","action":"user.delete","result":"refused","override":"permanent",` +
	`"error":"cleo shares UID 1001 with demo-alias; the delete is refused because it could not be undone exactly"}`

func TestRefusalThatPermanentLiftsAsksASecondTimeAndRunsWithPermanent(t *testing.T) {
	for _, tt := range []struct {
		name        string
		lang        i18n.Lang
		ask, warned string
	}{
		{"english", i18n.English, "Do it anyway?", "The change cannot be undone"},
		{"german", i18n.German, "Trotzdem ausführen?", "kann nicht rückgängig gemacht werden"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, f := systemModel(t, tt.lang, wideWidth, 40)
			f.report = inexactReport
			toUser(t, m, "cleo")
			send(m, "d", "ctrl+s", "y")
			screen := flat(m.render())
			if !strings.Contains(screen, tt.ask) || !strings.Contains(screen, tt.warned) || !strings.Contains(screen, "could not be undone exactly") {
				t.Fatalf("the second question:\n%s", screen)
			}
			if got := f.lastArgs(t); got[len(got)-1] != "cleo" {
				t.Fatalf("the first run carried permanent: %q", got)
			}
			send(m, "y")
			if got := f.lastArgs(t); got[len(got)-1] != "permanent" || got[len(got)-2] != "cleo" {
				t.Fatalf("the second run: %q", got)
			}
		})
	}
}

func TestSecondQuestionIsDroppedByNoAndNeverRepeated(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = inexactReport
	toUser(t, m, "cleo")
	send(m, "d", "ctrl+s", "y")
	runs := len(f.reqs)
	send(m, "n")
	if len(f.reqs) != runs {
		t.Fatalf("no ran something: %v", f.reqs)
	}
	toUser(t, m, "cleo")
	send(m, "d", "ctrl+s", "y", "y")
	if screen := flat(m.render()); strings.Contains(screen, "Do it anyway?") || !strings.Contains(screen, "Not changed:") {
		t.Fatalf("the refusal with permanent is asked again:\n%s", screen)
	}
}

func TestRefusalWithoutAnOverrideIsNeverOffered(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = `{"journal_id":"","action":"user.delete","result":"refused","override":"","error":"cleo still has running processes; end them first"}`
	toUser(t, m, "cleo")
	send(m, "d", "ctrl+s", "y")
	if screen := flat(m.render()); strings.Contains(screen, "Do it anyway?") || !strings.Contains(screen, "Not changed: cleo still has running") {
		t.Fatalf("screen:\n%s", screen)
	}
}
