package controlcli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/cli"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

func TestASessionRunsTheCommandsOfAnOpenStation(t *testing.T) {
	st, err := ownstation.New(t.Context(), ownstation.Options{Dir: filepath.Join(t.TempDir(), "control")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewSession(t.Context(), st)
	host := pairclienttest.StartInvited(t, "office", backupKey)
	redeem := func() (string, error) {
		out, err := s.Command([]string{"control", "redeem", "--stdin", "--output", "json"}, []byte(host.Token))
		return string(out), err
	}
	if _, err := redeem(); err == nil {
		t.Fatal("a locked station coupled a host")
	}
	if _, err := st.Create(passphrase); err != nil {
		t.Fatal(err)
	}
	if out, err := redeem(); err != nil || !strings.Contains(out, "office") || strings.Contains(out, host.Token) {
		t.Fatalf("redeem: %q, %v", out, err)
	}
	res, err := s.ControlHosts(t.Context(), true)
	if err != nil || len(res.Hosts) != 1 || res.Hosts[0].State != control.HostReachable {
		t.Fatalf("hosts = %+v, %v", res, err)
	}

	// The failure keeps its next step, which the interface shows, and names no sudo.
	_, err = s.Command([]string{"control", "group", "rename", "--", "Nobody", "Family"}, nil)
	var f *cli.Failure
	if !errors.As(err, &f) || f.NextStep == "" || strings.Contains(f.Message+f.NextStep, "sudo") {
		t.Fatalf("a refused command: %v", err)
	}
	if _, err := s.Command([]string{"control", "nothing"}, nil); err == nil {
		t.Fatal("an unknown command counts as run")
	}
}
