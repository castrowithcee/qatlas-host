package recipe

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"testing"
)

const connected = `{"Version":"1.80.0-example","BackendState":"Running","TailscaleIPs":["100.64.0.7","fd7a:115c:a1e0::7","not-an-ip"],
"Self":{"DNSName":"host1.example.ts.net.","TailscaleIPs":["100.64.0.7"]},"CurrentTailnet":{"Name":"example.org"}}`

func TestParseStates(t *testing.T) {
	for backend, want := range map[string]TailscaleState{"Running": TailscaleConnected, "NeedsLogin": TailscaleNeedsLogin, "NeedsMachineAuth": TailscaleNeedsApproval,
		"TailscaleStopped": TailscaleStopped, "TailscaleStarting": TailscaleStarting, "NoState": TailscaleStarting, "Surprise": TailscaleUnknown, "": TailscaleUnknown} {
		st, err := ParseTailscale([]byte(fmt.Sprintf(`{"BackendState":%q}`, backend)))
		if err != nil || st.State != want || len(st.Addresses) != 0 {
			t.Errorf("%q: %+v %v", backend, st, err)
		}
	}
}

func TestParseConnectedHasAddressesAndName(t *testing.T) {
	st, err := ParseTailscale([]byte(connected))
	if err != nil || st.State != TailscaleConnected || st.Name != "host1.example.ts.net" || st.Network != "example.org" || st.Version != "1.80.0-example" {
		t.Fatalf("%+v %v", st, err)
	}
	if len(st.Addresses) != 2 || st.Addresses[0].String() != "100.64.0.7" || st.Addresses[1].String() != "fd7a:115c:a1e0::7" {
		t.Fatalf("addresses %v", st.Addresses)
	}
}

func TestParseUsesTheAddressesOfSelfAndNoneWhenNotConnected(t *testing.T) {
	st, _ := ParseTailscale([]byte(`{"BackendState":"Running","Self":{"TailscaleIPs":["100.64.0.9"]}}`))
	if len(st.Addresses) != 1 || st.Addresses[0].String() != "100.64.0.9" {
		t.Fatalf("%v", st.Addresses)
	}
	st, _ = ParseTailscale([]byte(`{"BackendState":"TailscaleNeedsLogin","TailscaleIPs":["100.64.0.9"]}`))
	if len(st.Addresses) != 0 {
		t.Fatalf("a host that is not connected shows %v", st.Addresses)
	}
	if _, err := ParseTailscale([]byte("not json")); err == nil {
		t.Fatal("bad output accepted")
	}
}

func TestReadMapsTheFailuresOfTheClient(t *testing.T) {
	run := func(out string, err error) TailscaleRunner {
		return func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name != "tailscale" || len(args) != 2 || args[0] != "status" || args[1] != "--json" {
				t.Errorf("unexpected call %s %v", name, args)
			}
			return []byte(out), err
		}
	}
	for _, c := range []struct {
		run  TailscaleRunner
		want TailscaleState
		fail bool
	}{
		{run(connected, nil), TailscaleConnected, false},
		{run("", fmt.Errorf("tailscale: %w", exec.ErrNotFound)), TailscaleNotInstalled, false},
		{run("", errors.New("tailscale: exit status 1: failed to connect to local tailscaled; it doesn't appear to be running")), TailscaleNotRunning, false},
		{run("", errors.New("tailscale: exit status 2: boom")), "", true},
	} {
		st, err := ReadTailscale(context.Background(), c.run)
		if (err != nil) != c.fail || st.State != c.want {
			t.Errorf("%+v %v", st, err)
		}
	}
}
