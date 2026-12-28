package deploysetup

import (
	"context"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
)

func TestRefreshBreakInReactionInstallsItsUnitsAndSwitchesNothingOn(t *testing.T) {
	f, calls := helperHost(t, false)
	if err := f.host.RefreshBreakInReaction(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := BreakInReaction()
	if f.read(r.SocketPath) != string(r.SocketUnit) || f.read(r.TemplatePath) != string(r.TemplateUnit) {
		t.Error("the units were not written as embedded")
	}
	// The socket finds its template by the name alone.
	if path.Base(r.TemplatePath) != strings.TrimSuffix(r.Socket, ".socket")+"@"+".service" {
		t.Errorf("template %s does not belong to %s", r.TemplatePath, r.Socket)
	}
	if want := []string{"systemctl daemon-reload", "systemctl enable --now " + r.Socket}; !slices.Equal(*calls, want) {
		t.Fatalf("commands %q, want %q", *calls, want)
	}
	plan, err := f.host.PlanBreakInReaction(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Commands() {
		if strings.Contains(c, breakin.SettingFile) {
			t.Errorf("the plan touches the setting: %s", c)
		}
	}
}
