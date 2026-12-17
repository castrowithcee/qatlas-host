package service_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// netDeployer is a deployer that also removes the proxy network, and tells which stacks it was asked for.
type netDeployer struct {
	fakeDeployer
	removed []string
	note    string
	absent  bool // the engine has no network
}

func (d *netDeployer) RemoveProxyNetwork(_ context.Context, st stacks.Stack, _ compose.Logger) (bool, string, error) {
	d.removed = append(d.removed, st.Name)
	return !d.absent, d.note, nil
}

func networkReads() map[string][]any {
	return map[string][]any{control.StackNetworkShowCommand: {control.StackNetworkArgs{Stack: "plain-stack"}}}
}

const (
	netPlain  = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_APP_VERSION}\n"
	netHost   = netPlain + "  host:\n    image: registry.example.test/demo/host:1\n    network_mode: host\n"
	netJoined = netPlain + "    networks:\n      - qhost-proxy-plain-stack\nnetworks:\n  qhost-proxy-plain-stack:\n    external: true\n"
)

func netCall(t *testing.T, h *harness, command, stack, service string) (control.StackNetworkResult, error) {
	t.Helper()
	var res control.StackNetworkResult
	err := h.call(command, control.StackNetworkArgs{Stack: stack, Service: service}, &res)
	return res, err
}

// netDo is netCall for a command that must succeed.
func netDo(t *testing.T, h *harness, command, service string) control.StackNetworkResult {
	t.Helper()
	res, err := netCall(t, h, command, "plain-stack", service)
	if err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return res
}

func wantNet(t *testing.T, got control.StackNetworkResult, state string, changed bool, services ...string) {
	t.Helper()
	if got.State != state || got.Changed != changed || !slices.Equal(got.Services, services) {
		t.Fatalf("got %+v, want state %s, changed %v, services %v", got, state, changed, services)
	}
}

func wantText(t *testing.T, what, got string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(got, sub) {
			t.Fatalf("%s %q lacks %q", what, got, sub)
		}
	}
}

func writeCompose(t *testing.T, h *harness, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h.dir, "plain-stack", "compose.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNetworkJoinShowAndTheFileOfTheService(t *testing.T) {
	h := bound(t, &netDeployer{})
	before := netDo(t, h, control.StackNetworkShowCommand, "")
	wantNet(t, before, control.NetworkStateNone, false)
	if len(before.Candidates) == 0 || before.Candidates[0].Service != "app" || before.Candidates[0].Reason != "" {
		t.Fatalf("show lists no service to join: %+v", before.Candidates)
	}
	wantText(t, "network", before.Network, "qhost-proxy-plain-stack")

	res := netDo(t, h, control.StackNetworkJoinCommand, "app")
	wantNet(t, res, control.NetworkStateFile, true, "app")
	wantText(t, "file", res.File, filepath.Join(h.state, "networks"))
	wantText(t, "lines", res.Lines, "qhost-proxy-plain-stack", "external: true")
	wantText(t, "notice", res.Notice, "next rollout", "qhost stack deploy plain-stack")
	if _, err := os.Stat(res.File); err != nil {
		t.Fatalf("the file is not written: %v", err)
	}
	wantNet(t, netDo(t, h, control.StackNetworkJoinCommand, "app"), control.NetworkStateFile, false, "app")
	shown := netDo(t, h, control.StackNetworkShowCommand, "")
	wantNet(t, shown, control.NetworkStateFile, false, "app")
	if shown.File != res.File || shown.Lines != res.Lines {
		t.Fatalf("show = %+v, join = %+v", shown, res)
	}
	other, err := netCall(t, h, control.StackNetworkShowCommand, "demo-stack", "")
	if err != nil || other.State != control.NetworkStateNone {
		t.Fatalf("another stack is joined: %+v, %v", other, err)
	}
}

func TestNetworkLeaveRemovesTheFileAndTheNetwork(t *testing.T) {
	dep := &netDeployer{note: "the network stays"}
	h := bound(t, dep)
	file := netDo(t, h, control.StackNetworkJoinCommand, "app")
	left := netDo(t, h, control.StackNetworkLeaveCommand, "")
	wantNet(t, left, control.NetworkStateNone, true)
	wantText(t, "lines", left.Lines, file.Lines)
	wantText(t, "note", left.Note, "the network stays")
	if _, err := os.Stat(file.File); !os.IsNotExist(err) {
		t.Fatalf("the file is still there: %v", err)
	}
	wantText(t, "notice", left.Notice, "ends now", "next rollout")
	// The network is gone (the fake keeps answering "there"): state none with a network cleans up again.
	again := netDo(t, h, control.StackNetworkLeaveCommand, "")
	wantNet(t, again, control.NetworkStateNone, true)
	wantText(t, "notice", again.Notice, "still there")
	if !slices.Equal(dep.removed, []string{"plain-stack", "plain-stack"}) {
		t.Fatalf("the network was removed for %v", dep.removed)
	}
}

func TestNetworkLeaveWithoutAJoinAndWithoutANetworkChangesNothing(t *testing.T) {
	dep := &netDeployer{absent: true}
	h := bound(t, dep)
	res := netDo(t, h, control.StackNetworkLeaveCommand, "")
	wantNet(t, res, control.NetworkStateNone, false)
	wantText(t, "notice", res.Notice, "Nothing changed")
	if res.Note != "" || len(dep.removed) != 1 {
		t.Fatalf("note = %q, removed = %v", res.Note, dep.removed)
	}
}

func TestNetworkRefusalsNameTheReason(t *testing.T) {
	h := bound(t, &netDeployer{})
	writeCompose(t, h, netHost)
	for service, way := range map[string]string{"host": "network_mode: host", "nope": "its services are app, host", "": "name the service"} {
		_, err := netCall(t, h, control.StackNetworkJoinCommand, "plain-stack", service)
		wantCode(t, err, control.CodeInvalid)
		wantWay(t, err, way)
	}
	_, err := netCall(t, h, control.StackNetworkJoinCommand, "nope", "app")
	wantCode(t, err, control.CodeNoSuchStack)
	_, err = netCall(t, h, control.StackNetworkShowCommand, "../x", "")
	wantCode(t, err, control.CodeInvalid)
	_, err = netCall(t, h, control.StackNetworkAdoptCommand, "plain-stack", "")
	wantCode(t, err, control.CodeInvalid)
	wantNet(t, netDo(t, h, control.StackNetworkShowCommand, ""), control.NetworkStateNone, false)
}

func TestNetworkInTheComposeFileIsRecognizedAndAdopted(t *testing.T) {
	h := bound(t, &netDeployer{})
	writeCompose(t, h, netJoined)
	shown := netDo(t, h, control.StackNetworkShowCommand, "")
	wantNet(t, shown, control.NetworkStateCompose, false, "app")
	wantText(t, "file", shown.File)
	_, err := netCall(t, h, control.StackNetworkAdoptCommand, "plain-stack", "other")
	wantCode(t, err, control.CodeInvalid)

	res := netDo(t, h, control.StackNetworkAdoptCommand, "")
	wantNet(t, res, control.NetworkStateCompose, true, "app")
	wantText(t, "notice", res.Notice, "remove them yourself")
	if _, err := os.Stat(res.File); err != nil {
		t.Fatalf("the file is not written: %v", err)
	}
	// The user removes the lines: the file takes over.
	writeCompose(t, h, netPlain)
	wantNet(t, netDo(t, h, control.StackNetworkShowCommand, ""), control.NetworkStateFile, false, "app")
}

func TestNetworkLeaveKeepsAJoinOfTheComposeFile(t *testing.T) {
	dep := &netDeployer{}
	h := bound(t, dep)
	writeCompose(t, h, netJoined)
	res := netDo(t, h, control.StackNetworkLeaveCommand, "")
	wantNet(t, res, control.NetworkStateCompose, false, "app")
	wantText(t, "notice", res.Notice, "Remove its lines")
	if len(dep.removed) != 0 {
		t.Fatalf("the network was removed for %v", dep.removed)
	}
}

func TestNetworkLeaveWithoutADeployerSaysHowToRemoveTheNetwork(t *testing.T) {
	h := bound(t, &fakeDeployer{})
	netDo(t, h, control.StackNetworkJoinCommand, "app")
	wantText(t, "note", netDo(t, h, control.StackNetworkLeaveCommand, "").Note, "docker network rm qhost-proxy-plain-stack")
}

func TestNetworkTwoServicesJoinAndOneLeavesWhileTheOtherStays(t *testing.T) {
	dep := &netDeployer{}
	h := bound(t, dep)
	writeCompose(t, h, netPlain+"  api:\n    image: registry.example.test/demo/api:1\n")
	root := t.TempDir()
	old := recipe.StackRoot
	recipe.StackRoot = root
	t.Cleanup(func() { recipe.StackRoot = old })
	list := routes.List{Version: routes.FormatVersion, Routes: []routes.Route{
		{Domain: "www.example.test", Cert: routes.CertACME, Target: routes.Target{Kind: routes.KindStack, Stack: "plain-stack", Service: "app", Port: 80}},
		{Domain: "api.example.test", Cert: routes.CertACME, Target: routes.Target{Kind: routes.KindStack, Stack: "plain-stack", Service: "api", Port: 80}},
	}}
	if err := routes.WriteFile(filepath.Join(root, routes.ListRel), list); err != nil {
		t.Fatal(err)
	}

	netDo(t, h, control.StackNetworkJoinCommand, "app")
	both := netDo(t, h, control.StackNetworkJoinCommand, "api")
	wantNet(t, both, control.NetworkStateFile, true, "api", "app")
	wantText(t, "lines", both.Lines, "api.plain-stack.qhost", "app.plain-stack.qhost")

	shown := netDo(t, h, control.StackNetworkShowCommand, "")
	if len(shown.Routes) != 2 {
		t.Fatalf("show names the routes %+v", shown.Routes)
	}
	left := netDo(t, h, control.StackNetworkLeaveCommand, "api")
	wantNet(t, left, control.NetworkStateFile, true, "app")
	if len(left.Routes) != 1 || left.Routes[0].Domain != "api.example.test" {
		t.Fatalf("leave names the routes %+v", left.Routes)
	}
	wantText(t, "notice", left.Notice, "next rollout", "other services stay joined")
	if len(dep.removed) != 0 {
		t.Fatalf("the network was removed for %v", dep.removed)
	}
	_, err := netCall(t, h, control.StackNetworkLeaveCommand, "plain-stack", "api")
	wantCode(t, err, control.CodeInvalid)

	last := netDo(t, h, control.StackNetworkLeaveCommand, "app")
	wantNet(t, last, control.NetworkStateNone, true)
	if len(dep.removed) != 1 {
		t.Fatalf("the network was not removed with the last join: %v", dep.removed)
	}
}
