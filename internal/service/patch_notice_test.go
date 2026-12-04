package service

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func patchNotes(available string) []engine.PatchNote {
	return []engine.PatchNote{{Service: "app", Image: "registry.example.test/app", Current: "1.2.3", Available: available}}
}

func TestPatchNoticeIsSentOncePerTargetAcrossARestart(t *testing.T) {
	e := newNoticeEnv(t)
	first := e.start(t)
	e.add(t, first, "ops", "patch-available")

	first.patchAvailable("web", patchNotes("1.2.5"))
	e.await(t, 1)
	first.patchAvailable("web", patchNotes("1.2.5"))
	first.close()

	second := e.start(t)
	defer second.close()
	second.patchAvailable("web", patchNotes("1.2.5"))
	second.patchAvailable("web", patchNotes("1.2.6"))
	second.close()
	e.await(t, 2)
	if got := e.count(); got != 2 {
		t.Fatalf("receiver saw %d requests, want 2", got)
	}
	if !strings.Contains(e.bodies[0], `"event":"patch-available"`) || !strings.Contains(e.bodies[0], `"available":"1.2.5"`) ||
		!strings.Contains(e.bodies[1], `"available":"1.2.6"`) {
		t.Fatalf("bodies = %q", e.bodies)
	}
}

func TestPatchNoticeGoesOnlyToChannelsThatSelectIt(t *testing.T) {
	e := newNoticeEnv(t)
	n := e.start(t)
	defer n.close()
	e.add(t, n, "updates", "update-available")
	n.patchAvailable("web", patchNotes("1.2.5"))
	n.close()
	if got := e.count(); got != 0 {
		t.Fatalf("receiver saw %d requests, want 0", got)
	}
}
