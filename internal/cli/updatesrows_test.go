package cli

import (
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/updates"
)

func TestUpdateRowsJoinImagesOfASharedVariable(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	up := func(image, current string) control.UpdateInfo {
		return control.UpdateInfo{Variable: "APP_VERSION", Image: image, Current: current, Selected: "1.3.0", Status: "update"}
	}
	res := control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "s", Checked: at, Items: []control.UpdateInfo{
		up("reg.example.test/web", "1.2.0"), up("reg.example.test/api", "1.2.0"), up("reg.example.test/exporter", "1.1.0"),
	}}}}
	rows := updateRows(res)
	if len(rows) != 2 || rows[0]["images"] != "reg.example.test/web,reg.example.test/api" || rows[1]["images"] != "reg.example.test/exporter" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestUpdateRowsShowTheErrorOfTheFailedImage(t *testing.T) {
	res := control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "s", Checked: time.Now(), Items: []control.UpdateInfo{
		{Variable: "V", Image: "a", Status: "error", Error: updates.TextPeerFailed},
		{Variable: "V", Image: "b", Status: "error", Error: "registry unreachable"},
	}}}}
	rows := updateRows(res)
	if len(rows) != 1 || rows[0]["error"] != "b: registry unreachable" || rows[0]["images"] != "a,b" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestUpdateRowsShowAGroupAsOneRow(t *testing.T) {
	up := func(variable, image string) control.UpdateInfo {
		return control.UpdateInfo{Variable: variable, Image: image, Group: "acme", Current: "1.0.0", Selected: "1.3.0", Status: "update"}
	}
	res := control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "s", Checked: time.Now(), Items: []control.UpdateInfo{
		up("SCHED_VERSION", "reg.example.test/acme/sched"), up("RUNNER_VERSION", "reg.example.test/acme/runner"),
		{Variable: "DB_VERSION", Image: "reg.example.test/other/db", Current: "1.0.0", Selected: "1.0.0", Status: "current"},
	}}}}
	rows := updateRows(res)
	if len(rows) != 2 || rows[0]["variable"] != "SCHED_VERSION,RUNNER_VERSION" || rows[0]["group"] != "acme" || rows[1]["group"] != nil {
		t.Fatalf("rows = %v", rows)
	}
}
