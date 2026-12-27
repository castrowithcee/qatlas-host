package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

func ptr[T any](v T) *T { return &v }

func win(days window.Days, start int, dur time.Duration) window.Window {
	return window.Window{Days: days, Start: start, Duration: dur, Zone: "UTC"}
}

func paths(t *testing.T) Paths {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "qhost")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return Paths{File: filepath.Join(dir, "schedule.json"), Window: filepath.Join(root, "deploy", "window.json"), State: filepath.Join(root, "state")}
}

func TestPlacesFollowTheAnchorAndKeepTheWindowDuration(t *testing.T) {
	s := Schedule{Days: window.EveryDay, Anchor: 60, Gap: 2 * time.Hour, Duration: 90 * time.Minute, Zone: "UTC"}
	var got []int
	for _, p := range s.Places() {
		got = append(got, p.Start)
	}
	if got[0] != 60 || got[1] != 180 || got[2] != 300 {
		t.Fatalf("places = %v, want 01:00 03:00 05:00", got)
	}
	if w := s.Deployment(); w != win(window.EveryDay, 180, 90*time.Minute) {
		t.Fatalf("window = %+v", w)
	}
	if ps := s.Places(); ps[0].Set || !ps[1].Set || ps[2].Set {
		t.Fatalf("only the deployment has a task: %+v", ps)
	}
	if ps := s.PlacesWith(true, false); !ps[0].Set || ps[0].Name != PlaceBackup || ps[0].Start != 60 || ps[2].Set {
		t.Fatalf("the backup is set up: %+v", ps)
	}
}

func TestPlacesAfterMidnightFallOnTheNextWeekday(t *testing.T) {
	mon := window.Days(1 << time.Monday)
	s := Schedule{Days: mon, Anchor: 23 * 60, Gap: 2 * time.Hour, Duration: time.Hour, Zone: "UTC"}
	ps := s.Places()
	if ps[0].Days != mon || ps[1].Start != 60 || ps[1].Days != window.Days(1<<time.Tuesday) {
		t.Fatalf("places = %+v", ps)
	}
	// The window round trips, also across midnight, so a host never moves its deployment.
	w := win(window.Days(1<<time.Tuesday), 60, time.Hour)
	if back := FromWindow(w, 2*time.Hour); back != s {
		t.Fatalf("from window = %+v, want %+v", back, s)
	}
}

func TestGapLimits(t *testing.T) {
	for in, ok := range map[string]bool{"2h": true, "15m": true, "8h": true, "14m": false, "9h": false, "0m": false, "x": false} {
		if _, err := ParseGap(in); (err == nil) != ok {
			t.Errorf("ParseGap(%q) = %v, want ok %v", in, err, ok)
		}
	}
}

func TestAdoptionKeepsTheDeploymentTime(t *testing.T) {
	cases := map[string]struct {
		window *window.Window
		anchor int
		days   window.Days
	}{
		"window at 03:00":    {ptr(win(window.Days(1<<time.Monday|1<<time.Friday), 180, 2*time.Hour)), 60, window.Days(1<<time.Monday | 1<<time.Friday)},
		"no window":          {nil, 60, window.EveryDay},
		"window at 01:00":    {ptr(win(window.Days(1<<time.Monday), 60, time.Hour)), 23 * 60, window.Days(1 << time.Sunday)},
		"window at 02:00":    {ptr(win(window.EveryDay, 120, time.Hour)), 0, window.EveryDay},
		"window past 2h gap": {ptr(win(window.EveryDay, 0, time.Hour)), 22 * 60, window.EveryDay},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := paths(t)
			want := window.Default()
			if c.window != nil {
				want = *c.window
				if err := window.WriteHost(p.Window, want); err != nil {
					t.Fatal(err)
				}
			}
			s, src, err := Read(p)
			if err != nil || src != SourceWindow || s.Anchor != c.anchor || s.Days != c.days || s.Gap != DefaultGap || s.Deployment() != want {
				t.Fatalf("read = %+v, %q, %v", s, src, err)
			}
			if _, err := os.Stat(p.File); err == nil {
				t.Fatal("a read wrote the schedule file")
			}
		})
	}
}

func TestWindowSetMovesTheAnchorAndKeepsTheGap(t *testing.T) {
	p := paths(t)
	if _, err := Set(p, Change{Gap: ptr(90 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	w, stored, err := SetWindow(p, window.Change{Start: ptr(240)})
	if err != nil || !stored || w.Start != 240 {
		t.Fatalf("set = %+v, %v, %v", w, stored, err)
	}
	s, src, err := Read(p)
	if err != nil || src != SourceFile || s.Anchor != 150 || s.Gap != 90*time.Minute {
		t.Fatalf("read = %+v, %q, %v", s, src, err)
	}
	if got, _, _ := window.ReadHost(p.Window); got.Start != 240 {
		t.Fatalf("host window = %+v", got)
	}
}

func TestWindowSetFromTheDefaultPutsTheAnchorTwoHoursBefore(t *testing.T) {
	p := paths(t)
	if _, _, err := SetWindow(p, window.Change{Start: ptr(240)}); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := Read(p); s.Anchor != 120 {
		t.Fatalf("anchor = %d, want 02:00", s.Anchor)
	}
}

func TestOlderReleaseChangingTheWindowStaysAuthoritative(t *testing.T) {
	p := paths(t)
	if _, err := Set(p, Change{Anchor: ptr(60), Gap: ptr(time.Hour), Zone: ptr("UTC")}); err != nil {
		t.Fatal(err)
	}
	// An older release writes only the window.
	old := win(window.Days(1<<time.Sunday), 5*60, 3*time.Hour)
	if err := window.WriteHost(p.Window, old); err != nil {
		t.Fatal(err)
	}
	s, src, err := Read(p)
	if err != nil || src != SourceWindow || s.Deployment() != old || s.Gap != time.Hour {
		t.Fatalf("read = %+v, %q, %v", s, src, err)
	}
	// The next change starts from the window and writes both again.
	if _, _, err := SetWindow(p, window.Change{Start: ptr(6 * 60)}); err != nil {
		t.Fatal(err)
	}
	if s, src, _ := Read(p); src != SourceFile || s.Anchor != 5*60 || s.Deployment().Days != old.Days {
		t.Fatalf("read = %+v, %q", s, src)
	}
}

func TestInstanceWindowsAreNotTouched(t *testing.T) {
	p := paths(t)
	own := filepath.Join(filepath.Dir(p.State), "state", "window.json")
	const doc = `{"schema":2,"own":true,"days":["mon"],"start":"22:00","duration":"1h","zone":"UTC"}`
	formatnumtest.Seed(t, own, doc)
	if _, _, err := SetWindow(p, window.Change{Start: ptr(240)}); err != nil {
		t.Fatal(err)
	}
	formatnumtest.Unchanged(t, own, doc)
}

func TestUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", fileSchema, `"days":["mon"],"anchor":"01:00","gap":"2h","duration":"2h","zone":"UTC"`) {
		t.Run(name, func(t *testing.T) {
			p := paths(t)
			formatnumtest.Seed(t, p.File, doc)
			_, _, err := Read(p)
			formatnumtest.Refused(t, err, p.File)
			_, _, err = SetWindow(p, window.Change{Start: ptr(240)})
			formatnumtest.Refused(t, err, p.File)
			formatnumtest.Unchanged(t, p.File, doc)
			if _, err := os.Stat(p.Window); err == nil {
				t.Fatal("the window was written although the schedule was refused")
			}
		})
	}
}

func TestMissingFolderStoresOnlyTheWindow(t *testing.T) {
	p := paths(t)
	p.File = filepath.Join(filepath.Dir(p.Window), "none", "schedule.json")
	if _, stored, err := SetWindow(p, window.Change{Start: ptr(240)}); err != nil || stored {
		t.Fatalf("stored = %v, %v", stored, err)
	}
	if w, ok, _ := window.ReadHost(p.Window); !ok || w.Start != 240 {
		t.Fatalf("window = %+v", w)
	}
}

func TestFileModeAndGroup(t *testing.T) {
	p := paths(t)
	if _, err := Set(p, Change{Gap: ptr(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(p.File); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("file = %v, %v", info, err)
	}
}

func TestSetRefusesAHostWithoutTheFolder(t *testing.T) {
	p := paths(t)
	p.File = filepath.Join(filepath.Dir(p.Window), "none", "schedule.json")
	if _, err := Set(p, Change{Gap: ptr(time.Hour)}); !errors.Is(err, ErrNoFolder) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(p.Window); err == nil {
		t.Fatal("the window was written")
	}
}

func TestSlotEnd(t *testing.T) {
	s := Schedule{Days: window.EveryDay, Anchor: 2 * 60, Gap: 2 * time.Hour, Duration: 30 * time.Minute, Zone: "UTC"}
	at := func(h, m int) time.Time { return time.Date(2030, 1, 2, h, m, 0, 0, time.UTC) }
	for _, tc := range []struct {
		place string
		now   time.Time
		want  time.Time
	}{
		{PlaceBackup, at(2, 10), at(4, 0)},      // no duration: until the deployment place opens
		{PlaceDeployment, at(4, 10), at(4, 30)}, // own duration
		{PlaceHostUpdates, at(6, 5), at(26, 0)}, // next place is the backup of the next day
		{PlaceHostUpdates, at(5, 0), at(5, 0)},  // outside its slot: no time to wait
		{PlaceDeployment, at(12, 0), at(12, 0)},
	} {
		got, err := s.SlotEnd(tc.place, tc.now)
		if err != nil || !got.Equal(tc.want) {
			t.Errorf("SlotEnd(%s, %s) = %s, %v; want %s", tc.place, tc.now, got, err, tc.want)
		}
	}
	if _, err := s.SlotEnd("nope", at(1, 0)); err == nil {
		t.Error("an unknown place gave no error")
	}
}

// The comparison follows the updates every day and never lies on the backup of the next day.
func TestTheProgramCheckFollowsTheUpdates(t *testing.T) {
	for gap, want := range map[time.Duration]int{15 * time.Minute: 2*60 + 45, 2 * time.Hour: 8 * 60, MaxGap: 20 * 60} {
		s := Schedule{Days: window.EveryDay, Anchor: 2 * 60, Gap: gap, Duration: time.Hour, Zone: "UTC"}
		if got := s.ProgramCheck(); got != want || got == s.Anchor {
			t.Errorf("gap %s: %d, want %d", gap, got, want)
		}
		if got := s.FileCheck(); got != want+30 || got == s.Anchor {
			t.Errorf("gap %s: the look for changed files at %d", gap, got)
		}
	}
}
