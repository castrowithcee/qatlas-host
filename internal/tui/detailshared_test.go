package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func sharedUpdates() control.UpdatesResult {
	up := func(image string) control.UpdateInfo {
		return control.UpdateInfo{Variable: "APP_VERSION", Image: image, Current: "1.2.0", Selected: "1.3.0", Status: "update"}
	}
	return control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "s", Checked: time.Now(),
		Items: []control.UpdateInfo{up("reg.example.test/web"), up("reg.example.test/api"), up("reg.example.test/exporter")}}}}
}

func TestStackDetailShowsASharedVariableAsOneBlock(t *testing.T) {
	m := newSettingsModel(t, demoBackend())
	m.snap.updates = sharedUpdates()
	lines := strings.Join(m.versionLines("", "s", 120), "\n")
	if n := strings.Count(lines, "APP_VERSION"); n != 1 || !strings.Contains(lines, "reg.example.test/web, reg.example.test/api, reg.example.test/exporter") {
		t.Fatalf("lines:\n%s", lines)
	}
}

func TestSudoRowsKeepTheImagesOfASharedVariable(t *testing.T) {
	rows := []updateRow{{Stack: "s", Variable: "APP_VERSION", Current: "1.2.0", Available: "1.3.0", Status: "update",
		Images: "reg.example.test/web,reg.example.test/api"}}
	m := newSettingsModel(t, demoBackend())
	m.snap.updates = updatesOf(rows)
	m.snap.updates.Stacks[0].Checked = time.Now()
	lines := strings.Join(m.versionLines("", "s", 120), "\n")
	if n := strings.Count(lines, "APP_VERSION"); n != 1 || !strings.Contains(lines, "reg.example.test/web, reg.example.test/api") {
		t.Fatalf("lines:\n%s", lines)
	}
}

func TestPromoteSourceNamesASharedVariableOnce(t *testing.T) {
	m := newSettingsModel(t, demoBackend())
	res := sharedUpdates()
	// An image with another current value stays a block of its own, but the source version is shown once.
	res.Stacks[0].Items = append(res.Stacks[0].Items,
		control.UpdateInfo{Variable: "APP_VERSION", Image: "reg.example.test/job", Current: "1.0.0", Selected: "1.3.0", Status: "update"})
	m.snap.updates = res
	r := stackRow{name: "s", promote: promoteView{name: "src", versions: map[string]string{"APP_VERSION": "1.3.0"}}}
	lines := strings.Join(m.sourceLines(r, 120), "\n")
	if n := strings.Count(lines, "APP_VERSION"); n != 1 {
		t.Fatalf("lines:\n%s", lines)
	}
}
