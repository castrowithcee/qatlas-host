package hostchange

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
)

func TestSecurityReactionIsSwitchedAndUndone(t *testing.T) {
	w, r := newSecurityFixture(t)
	path := filepath.Join(w.root, breakin.SettingFile)
	want := func(on bool, long time.Duration) {
		t.Helper()
		if s, err := breakin.ReadSetting(path, uint32(os.Getuid())); err != nil || s.On != on || s.BlockTime != long {
			t.Fatalf("setting %+v, %v", s, err)
		}
	}
	apply := func(args ...string) Entry {
		t.Helper()
		res, err := r.Apply(t.Context(), ActionSecurityReaction, args, nil)
		applied(t, res, err)
		return res.Entry
	}
	on := apply("on")
	want(true, time.Hour)
	for _, text := range []string{"at once and without asking", "lock out an administrator too", "for 1 hour", "marked as known", "ends exactly this login"} {
		if !strings.Contains(on.Sentence, text) {
			t.Errorf("the sentence lacks %q: %s", text, on.Sentence)
		}
	}
	longer := apply("on", "24h")
	want(true, 24*time.Hour)
	apply("off")
	want(false, 24*time.Hour)
	if _, err := r.Apply(t.Context(), ActionSecurityReaction, []string{"off"}, nil); !isMoot(err) {
		t.Fatalf("off twice: %v", err)
	}
	if res, err := r.Undo(t.Context(), longer.ID); err == nil && res.Entry.Result == ResultApplied {
		t.Error("the undo of an earlier change wrote over the later one")
	}
	want(false, 24*time.Hour)
}

func isMoot(err error) bool {
	var refused *RefusedError
	return errors.As(err, &refused) && refused.Moot
}

func TestSecurityReactionRefusesWhatItCannotTake(t *testing.T) {
	w, r := newSecurityFixture(t)
	for _, args := range [][]string{nil, {"maybe"}, {"off", "1h"}, {"on", "25h"}, {"on", "2d"}, {"on", "59s"}, {"on", "0"}, {"on", "-1h"}, {"on", "1h", "x"}} {
		var bad *ArgumentError
		if _, err := r.Apply(t.Context(), ActionSecurityReaction, args, nil); !errors.As(err, &bad) {
			t.Errorf("%q: %v", args, err)
		}
	}
	mkfile(t, filepath.Join(w.root, breakin.SettingFile), `{"format":7}`, 0o640)
	var refused *RefusedError
	if _, err := r.Apply(t.Context(), ActionSecurityReaction, []string{"off"}, nil); !errors.As(err, &refused) {
		t.Errorf("a file of a newer version: %v", err)
	}
}
