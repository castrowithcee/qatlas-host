package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// releaseModel is a model of the running version v1.2.3 whose invented check answers st and err and counts its calls.
func releaseModel(t *testing.T, st SelfUpdateStatus, err error) (*Model, *int, *time.Duration) {
	t.Helper()
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	calls, limit := new(int), new(time.Duration)
	m.prefs.ReleaseCheck = true
	m.selfCheck = func(ctx context.Context) (SelfUpdateStatus, error) {
		*calls++
		if d, ok := ctx.Deadline(); ok {
			*limit = time.Until(d)
		}
		return st, err
	}
	return m, calls, limit
}

func TestHeaderShowsTheRunningVersionWithoutACheck(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	if h := header(m); !strings.Contains(h, "v1.2.3") || strings.Contains(h, "available") {
		t.Fatalf("header %q", h)
	}
}

func TestANewerReleaseShowsAvailableAndAClickStartsTheSelfUpdate(t *testing.T) {
	m, calls, limit := releaseModel(t, SelfUpdateStatus{Installed: "v1.2.3", Latest: "v1.3.0", Available: true}, nil)
	drain(m, m.releaseCmd())
	if *calls != 1 || *limit <= 0 || *limit > releaseTimeout {
		t.Fatalf("calls %d, limit %v", *calls, *limit)
	}
	if h := header(m); !strings.Contains(h, "v1.3.0") {
		t.Fatalf("header %q", h)
	}
	m.mouseOn = true
	m.render()
	clickOn(t, m, "v1.3.0")
	if !strings.Contains(flat(m.render()), "Update Qatlas Host from v1.2.3 to v1.3.0?") {
		t.Fatalf("the click did not ask to update qhost:\n%s", m.render())
	}
}

func TestTheVersionStepActsWhileAFieldTakesText(t *testing.T) {
	m, _, _ := releaseModel(t, SelfUpdateStatus{Installed: "v1.2.3", Latest: "v1.3.0", Available: true}, nil)
	drain(m, m.releaseCmd())
	m.mouseOn = true
	send(m, "/", "d")
	clickOn(t, m, "v1.3.0")
	if m.modal == nil || !strings.Contains(shown(m), "Update Qatlas Host from v1.2.3 to v1.3.0?") {
		t.Fatalf("the click did not ask to update qhost:\n%s", m.render())
	}
}

func TestAReleaseMarkIsGermanToo(t *testing.T) {
	m, _, _ := releaseModel(t, SelfUpdateStatus{Latest: "v1.3.0", Available: true}, nil)
	drain(m, m.releaseCmd())
	m.relocalize(i18n.German)
	if h := header(m); !strings.Contains(h, "v1.3.0") {
		t.Fatalf("header %q", h)
	}
}

func TestTheCheckStaysSilent(t *testing.T) {
	for name, tc := range map[string]struct {
		st   SelfUpdateStatus
		err  error
		edit func(*Model)
		runs int
	}{
		"failure":      {err: errors.New("no network"), runs: 1},
		"current":      {st: SelfUpdateStatus{Latest: "v1.2.3"}, runs: 1},
		"development":  {st: SelfUpdateStatus{Latest: "v9.9.9", Available: true}, edit: func(m *Model) { m.rel.version = "dev" }},
		"switched off": {st: SelfUpdateStatus{Latest: "v9.9.9", Available: true}, edit: func(m *Model) { m.prefs.ReleaseCheck = false }},
		"environment":  {st: SelfUpdateStatus{Latest: "v9.9.9", Available: true}, edit: func(m *Model) { m.rel.off = true }},
	} {
		t.Run(name, func(t *testing.T) {
			m, calls, _ := releaseModel(t, tc.st, tc.err)
			if tc.edit != nil {
				tc.edit(m)
			}
			drain(m, m.releaseCmd())
			if *calls != tc.runs || m.msgs.Toast().Text != "" || strings.Contains(header(m), "v9.9.9") {
				t.Fatalf("calls %d, message %v, header %q", *calls, m.msgs.Toast(), header(m))
			}
		})
	}
}

func TestTheCheckRunsAtMostOnceADayAndReadsTheSwitchEachTime(t *testing.T) {
	m, calls, _ := releaseModel(t, SelfUpdateStatus{}, nil)
	drain(m, m.releaseCmd())
	drain(m, m.releaseCmd())
	if *calls != 1 {
		t.Fatalf("%d checks within the day", *calls)
	}
	now := testNow
	m.now = func() time.Time { return now }
	now = now.Add(releaseEvery)
	m.prefs.ReleaseCheck = false
	drain(m, m.releaseCmd())
	m.prefs.ReleaseCheck = true
	drain(m, m.releaseCmd())
	if *calls != 2 {
		t.Fatalf("%d checks after a day", *calls)
	}
}

func TestTheDailyTickChecksAgain(t *testing.T) {
	m, calls, _ := releaseModel(t, SelfUpdateStatus{}, nil)
	drain(m, m.releaseCmd())
	m.now = func() time.Time { return testNow.Add(releaseEvery) }
	_, cmd := m.Update(releaseTickMsg{})
	drain(m, cmd)
	if *calls != 2 {
		t.Fatalf("%d checks", *calls)
	}
}

func TestTheSwitchInGeneralIsSavedAndAMissingKeyMeansOn(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tui.yaml")
	if p, _ := uiprefs.Load(path, schema); !p.ReleaseCheck {
		t.Fatal("a missing file does not switch the check on")
	}
	s := &savedPrefs{}
	m := generalModel(t, s)
	m.prefs.ReleaseCheck = true
	send(m, toGeneral...)
	toGeneralField(t, m, uiprefs.FieldReleaseCheck)
	send(m, "pick:next")
	send(m, save...)
	if len(s.calls) != 1 || s.calls[0].ReleaseCheck || m.prefs.ReleaseCheck {
		t.Fatalf("saved %+v", s.calls)
	}
	if err := uiprefs.Save(path, s.calls[0], schema); err != nil {
		t.Fatal(err)
	}
	if p, w := uiprefs.Load(path, schema); p.ReleaseCheck || len(w) != 0 {
		t.Fatalf("off did not survive saving and loading: %+v %v", p, w)
	}
}
