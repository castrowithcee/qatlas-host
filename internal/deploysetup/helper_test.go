package deploysetup

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/packaging"
)

func helperHost(t *testing.T, active bool) (*fakeHost, *[]string) {
	t.Helper()
	f := newFakeHost(t, baseGroups, basePasswd)
	var calls []string
	f.host.Run = func(_ context.Context, name string, args ...string) error {
		line := name + " " + strings.Join(args, " ")
		if strings.HasPrefix(line, "systemctl is-") {
			if active {
				return nil
			}
			return errors.New("no")
		}
		calls = append(calls, line)
		return nil
	}
	return f, &calls
}

func TestRefreshHelperInstallsAndStartsTheSocket(t *testing.T) {
	f, calls := helperHost(t, false)
	if err := f.host.RefreshHelper(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.read(HelperSocketPath()) != string(packaging.HelperSocketUnit) || f.read(HelperTemplatePath()) != string(packaging.HelperServiceUnit) {
		t.Fatal("the units were not written as embedded")
	}
	want := "systemctl daemon-reload|systemctl enable --now qhost-helper.socket"
	if got := strings.Join(*calls, "|"); got != want {
		t.Fatalf("commands %q, want %q", got, want)
	}
}

func TestRefreshHelperRestartsARunningSocketOnlyWhenAUnitChanged(t *testing.T) {
	f, calls := helperHost(t, true)
	f.put(HelperSocketPath(), "[Socket]\nSocketMode=0666\n")
	f.put(HelperTemplatePath(), string(packaging.HelperServiceUnit))
	if err := f.host.RefreshHelper(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.read(HelperSocketPath()) != string(packaging.HelperSocketUnit) {
		t.Fatal("the changed socket unit was not replaced")
	}
	want := "systemctl daemon-reload|systemctl enable --now qhost-helper.socket|systemctl restart qhost-helper.socket"
	if got := strings.Join(*calls, "|"); got != want {
		t.Fatalf("commands %q, want %q", got, want)
	}
	*calls = nil
	if err := f.host.RefreshHelper(context.Background()); err != nil || len(*calls) != 0 {
		t.Fatalf("a current host changed: %v %v", err, *calls)
	}
}

func TestRefreshHelperStopsAtAFailedStep(t *testing.T) {
	f, _ := helperHost(t, false)
	f.host.Run = func(context.Context, string, ...string) error { return errors.New("failed") }
	if err := f.host.RefreshHelper(context.Background()); err == nil {
		t.Fatal("a failed systemctl did not fail the refresh")
	}
}
