package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

type nopSystemctl struct{}

func (nopSystemctl) Run(context.Context, hostchange.Command) ([]byte, error) { return nil, nil }

func TestRevertUnitTransitionRenewsServicesOfOpenOrdersOnce(t *testing.T) {
	root := t.TempDir()
	var calls []string
	old := deploySetup
	t.Cleanup(func() { deploySetup = old })
	deploySetup.host.Run = func(_ context.Context, name string, args ...string) error {
		calls = append(calls, name+" "+args[0])
		return nil
	}
	dir := filepath.Join(root, roothelper.DefaultUnitDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const id = "20300102T030405.000000Z-abcdef"
	o := revertOrders(root)
	o.Exec = nopSystemctl{}
	if err := o.Add(context.Background(), id, time.Date(2030, 1, 2, 4, 0, 0, 0, time.UTC), true); err != nil {
		t.Fatal(err)
	}
	service := filepath.Join(dir, "qhost-revert-"+id+".service")
	timer := filepath.Join(dir, "qhost-revert-"+id+".timer")
	timerText, _ := os.ReadFile(timer)
	current, _ := os.ReadFile(service)
	if done, err := revertUnitTransition.done(context.Background(), root); !done || err != nil {
		t.Fatalf("done = %v, %v for a current service", done, err)
	}
	earlier := strings.Replace(string(current), "RestrictAddressFamilies=AF_UNIX AF_NETLINK", "PrivateNetwork=yes", 1)
	if err := os.WriteFile(service, []byte(earlier), 0o644); err != nil {
		t.Fatal(err)
	}
	if done, err := revertUnitTransition.done(context.Background(), root); done || err != nil {
		t.Fatalf("done = %v, %v for the earlier service", done, err)
	}
	if _, err := runTransitions(context.Background(), root, []transition{revertUnitTransition}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(service); string(got) != string(current) {
		t.Errorf("service:\n%s", got)
	}
	if got, _ := os.ReadFile(timer); string(got) != string(timerText) {
		t.Errorf("the timer changed:\n%s", got)
	}
	if strings.Join(calls, "|") != "systemctl daemon-reload" {
		t.Errorf("calls %q", calls)
	}
}
