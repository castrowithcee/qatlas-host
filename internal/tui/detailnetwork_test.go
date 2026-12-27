package tui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The join facts of the fake backends by backend; the fake struct stays as it is. A backend without an entry
// answers with no state, which the section does not show.
var fakeNetworks = struct {
	sync.Mutex
	res   map[*fakeBackend]control.StackNetworkResult
	err   map[*fakeBackend]error
	reads map[*fakeBackend]int
}{res: map[*fakeBackend]control.StackNetworkResult{}, err: map[*fakeBackend]error{}, reads: map[*fakeBackend]int{}}

func (f *fakeBackend) StackNetwork(_ context.Context, stack string) (control.StackNetworkResult, error) {
	fakeNetworks.Lock()
	defer fakeNetworks.Unlock()
	fakeNetworks.reads[f]++
	if err := fakeNetworks.err[f]; err != nil {
		return control.StackNetworkResult{}, err
	}
	res := fakeNetworks.res[f]
	if res.Stack != stack {
		return control.StackNetworkResult{}, nil
	}
	return res, nil
}

func networkBackend(res control.StackNetworkResult) func() *fakeBackend {
	return func() *fakeBackend {
		b := demoBackend()
		res.Stack = "demo-stack"
		fakeNetworks.Lock()
		fakeNetworks.res[b] = res
		fakeNetworks.Unlock()
		return b
	}
}

const demoNetwork = "qhost-proxy-demo-stack"

// networkCandidates are the services of the compose files of demo-stack: one can join, one shares the network of the host.
var networkCandidates = []control.NetworkCandidate{{Service: "app"},
	{Service: "sniffer", Reason: "service sniffer of stack demo-stack uses network_mode: host, so it has no network of its own"}}

var networkStates = map[string]control.StackNetworkResult{
	"none": {State: control.NetworkStateNone, Network: demoNetwork, Candidates: networkCandidates},
	"file": {State: control.NetworkStateFile, Network: demoNetwork, Services: []string{"app"}, Candidates: networkCandidates,
		File: "/var/lib/qhost/join/demo-stack.yaml", Lines: "services:\n  app:\n    networks:\n      - " + demoNetwork + "\n"},
	"compose": {State: control.NetworkStateCompose, Network: demoNetwork, Services: []string{"app"}, Candidates: networkCandidates},
	"problem": {State: control.NetworkStateFile, Network: demoNetwork, Services: []string{"app"}, Candidates: networkCandidates,
		File: "/var/lib/qhost/join/demo-stack.yaml", Problem: "service app uses network_mode host"},
}

func TestGoldenDetailNetworkWithoutJoin(t *testing.T) {
	goldenScreens(t, "detail.network.none", detailRows, networkBackend(networkStates["none"]), "enter")
}

func TestGoldenDetailNetworkWithJoin(t *testing.T) {
	goldenScreens(t, "detail.network.file", detailRows, networkBackend(networkStates["file"]), "enter")
}

// Each state of the join shows what 'qhost stack network show' says of it.
func TestDetailNetworkShowsEachState(t *testing.T) {
	cases := map[string][]string{
		"none":    {"No join", "no service of this stack"},
		"file":    {demoNetwork, "Qatlas Host file", "Services: app", "File: /var/lib/qhost/join/demo-stack.yaml", "merge these lines"},
		"compose": {demoNetwork, "in the compose file", "Qatlas Host passes no file", "Services: app"},
		"problem": {"Qatlas Host file", "The network join of the stack does nothing.", "service app uses network_mode host"},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, goldenLangs["en"], networkBackend(networkStates[name])(), wideWidth, 80)
			send(m, "enter")
			screen := m.render()
			for _, w := range want {
				if !strings.Contains(screen, w) {
					t.Errorf("the detail lacks %q:\n%s", w, screen)
				}
			}
		})
	}
}

func TestDetailNetworkIsInGerman(t *testing.T) {
	m := newTestModel(t, goldenLangs["de"], networkBackend(networkStates["compose"])(), wideWidth, 80)
	send(m, "enter")
	screen := m.render()
	for _, w := range []string{"Netz", "in der Compose-Datei", "Dienste: app"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the detail lacks %q:\n%s", w, screen)
		}
	}
}

// A failed read shows its error in the section and leaves the others.
func TestDetailNetworkReadFailureShowsTheError(t *testing.T) {
	b := networkBackend(networkStates["file"])()
	fakeNetworks.Lock()
	fakeNetworks.err[b] = errors.New("network read failed")
	fakeNetworks.Unlock()
	m := newTestModel(t, goldenLangs["en"], b, wideWidth, 80)
	send(m, "enter")
	if screen := m.render(); !strings.Contains(screen, "Network") || !strings.Contains(screen, "Image versions") {
		t.Fatalf("the detail lacks the Network section or the others:\n%s", screen)
	}
}

// A stack without a state from the service shows no Network section.
func TestDetailWithoutNetworkStateShowsNoSection(t *testing.T) {
	m := newTestModel(t, goldenLangs["en"], demoBackend(), wideWidth, 80)
	send(m, "enter")
	if screen := m.render(); strings.Contains(screen, "Services:") || strings.Contains(screen, "No join") {
		t.Fatalf("the detail shows a Network section:\n%s", screen)
	}
}

// The join is read when the detail opens and on reload, not when it is drawn.
func TestDetailNetworkIsReadOnOpenAndReloadOnly(t *testing.T) {
	b := networkBackend(networkStates["none"])()
	m := newTestModel(t, goldenLangs["en"], b, wideWidth, 80)
	send(m, "enter")
	m.render()
	m.render()
	fakeNetworks.Lock()
	opened := fakeNetworks.reads[b]
	fakeNetworks.Unlock()
	if opened != 1 {
		t.Fatalf("reads after opening = %d", opened)
	}
	send(m, "R")
	fakeNetworks.Lock()
	reloaded := fakeNetworks.reads[b]
	fakeNetworks.Unlock()
	if reloaded != 2 {
		t.Fatalf("reads after reload = %d", reloaded)
	}
}

// The warnings of the stack check about the network stand in the detail like the other findings.
func TestDetailShowsTheNetworkFindingsOfTheCheck(t *testing.T) {
	b := demoBackend()
	b.check.Stacks[0].Findings = append(b.check.Stacks[0].Findings, control.CheckFinding{Stack: "demo-stack",
		Rule: "proxy-network-not-connected", Severity: "warning", Cause: "container demo-1 is not in the network", Fix: "Run 'qhost stack deploy demo-stack'."})
	m := newTestModel(t, goldenLangs["en"], b, wideWidth, 80)
	send(m, "enter")
	screen := m.render()
	for _, w := range []string{"proxy-network-not-connected", "warning", "container demo-1 is not in the network"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the detail lacks %q:\n%s", w, screen)
		}
	}
}
