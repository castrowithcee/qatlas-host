package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The fake changes of the join: they record the call, then change the state the fake reads, as the service does.
func (f *fakeBackend) StackNetworkJoin(ctx context.Context, stack, service string) (control.StackNetworkResult, error) {
	if err := f.actCtx(ctx, "netjoin", stack+"/"+service); err != nil {
		return control.StackNetworkResult{}, err
	}
	return f.changeNetwork(func(r *control.StackNetworkResult) {
		r.State, r.Services, r.File, r.Changed = control.NetworkStateFile, []string{service}, "/var/lib/qhost/join/"+stack+".yaml", true
		r.Lines = "services:\n  " + service + ":\n    networks:\n      - " + r.Network + "\n"
	})
}

func (f *fakeBackend) StackNetworkLeave(ctx context.Context, stack, service string) (control.StackNetworkResult, error) {
	if err := f.actCtx(ctx, "netleave", strings.TrimSuffix(stack+"/"+service, "/")); err != nil {
		return control.StackNetworkResult{}, err
	}
	return f.changeNetwork(func(r *control.StackNetworkResult) {
		r.State, r.Services, r.File, r.Changed = control.NetworkStateNone, nil, "", true
		r.Note = "the container proxy-1 of another stack is still connected, so the network stays; remove it later with 'docker network rm " + r.Network + "'"
	})
}

func (f *fakeBackend) StackNetworkAdopt(ctx context.Context, stack, service string) (control.StackNetworkResult, error) {
	if err := f.actCtx(ctx, "netadopt", stack+"/"+service); err != nil {
		return control.StackNetworkResult{}, err
	}
	return f.changeNetwork(func(r *control.StackNetworkResult) { r.File, r.Changed = "/var/lib/qhost/join/demo-stack.yaml", true })
}

// changeNetwork edits the state the fake holds and returns the result of the change; the lines of an ended join
// stay in its result.
func (f *fakeBackend) changeNetwork(edit func(r *control.StackNetworkResult)) (control.StackNetworkResult, error) {
	fakeNetworks.Lock()
	defer fakeNetworks.Unlock()
	before := fakeNetworks.res[f]
	edit(&before)
	after := before
	if after.State == control.NetworkStateNone {
		before.Lines = ""
	}
	fakeNetworks.res[f] = before
	return after, nil
}

var (
	netJoinSudo  = []string{"stack", "network", "join", "--output", "json", "--", "demo-stack", "app"}
	netLeaveSudo = []string{"stack", "network", "leave", "--output", "json", "--", "demo-stack"}
	netAdoptSudo = []string{"stack", "network", "adopt", "--output", "json", "--", "demo-stack", "app"}
	netReport    = func(state, extra string) string {
		return `{"stack":"demo-stack","state":"` + state + `","network":"` + demoNetwork + `","services":["app"],"changed":true` + extra + `}`
	}
)

// dialogText is the text of the open dialog on its own, as it stands over the page.
func dialogText(m *Model) string {
	var parts []string
	for _, line := range strings.Split(m.render(), "\n") {
		if first, last := strings.Index(line, "║"), strings.LastIndex(line, "║"); first >= 0 && last > first {
			parts = append(parts, line[first+len("║"):last])
		}
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// containsDialog fails when the open dialog lacks a text.
func containsDialog(t *testing.T, m *Model, want ...string) {
	t.Helper()
	text := dialogText(m)
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Fatalf("the dialog lacks %q:\n%s", w, m.render())
		}
	}
}

func netModel(t *testing.T, state string) (*Model, *fakeBackend) {
	t.Helper()
	b := networkBackend(networkStates[state])()
	m := newTestModel(t, i18n.English, b, wideWidth, 80)
	m.euid = func() int { return 0 }
	send(m, toDetail...)
	return m, b
}

// Each state offers the changes that act on it, in the keys of the page and in its action overview.
func TestNetworkKeysAreOfferedWhereTheyAct(t *testing.T) {
	want := map[string][]string{
		"none":    {"Join network"},
		"file":    {"Join network", "End join"},
		"problem": {"Join network", "End join"},
		"compose": {"Keep join"},
	}
	for state, labels := range want {
		m, _ := netModel(t, state)
		var got []string
		for _, h := range m.detailHints() {
			if slices.Contains(networkActions, h.Action) {
				got = append(got, m.text.Lookup(h.Label))
			}
		}
		if !slices.Equal(got, labels) {
			t.Errorf("%s offers %v, want %v", state, got, labels)
		}
	}
}

func TestNetworkKeyThatDoesNotActDoesNothing(t *testing.T) {
	m, b := netModel(t, "compose")
	send(m, "+", "E")
	if m.modal != nil || m.pick != nil || len(b.actions()) != 0 {
		t.Fatalf("modal %v pick %v actions %v", m.modal != nil, m.pick != nil, b.actions())
	}
}

func TestNetworkJoinListsTheServicesAndRefusesOneThatCannotJoin(t *testing.T) {
	m, b := netModel(t, "none")
	send(m, "+")
	contains(t, m, "Join the proxy network", "app", "sniffer", "Cannot join: service sniffer of stack demo-stack uses network_mode: host")
	send(m, "down", "enter")
	if m.modal != nil || len(b.actions()) != 0 || !strings.Contains(toldNotice(m), "sniffer cannot join the network") {
		t.Fatalf("modal %v actions %v notice %q", m.modal != nil, b.actions(), toldNotice(m))
	}
}

func TestNetworkJoinAsksThenOffersTheRollout(t *testing.T) {
	m, b := netModel(t, "none")
	send(m, "+", "enter")
	containsDialog(t, m, "Join the service app of the stack demo-stack to its proxy network?", "takes effect at the next rollout")
	if len(b.actions()) != 0 {
		t.Fatalf("the service was called before y: %v", b.actions())
	}
	send(m, "y")
	if got := b.actions(); !slices.Equal(got, []string{"netjoin:demo-stack/app"}) {
		t.Fatalf("calls %v", got)
	}
	containsDialog(t, m, "takes effect at its next rollout. Roll it out now?", "Deploy now")
	send(m, "n")
	if got := b.actions(); !slices.Equal(got, []string{"netjoin:demo-stack/app"}) {
		t.Fatalf("a rollout started without the answer: %v", got)
	}
	contains(t, m, "Qatlas Host file", "Services: app")
	send(m, "+", "enter", "y", "y")
	if got := b.actions(); !slices.Contains(got, "deploy:demo-stack") {
		t.Fatalf("the rollout was not started: %v", got)
	}
}

func TestNetworkJoinWithoutRootRunsTheCommandThroughSudo(t *testing.T) {
	b := networkBackend(networkStates["none"])()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 80)
	f.report = netReport("file", "")
	send(m, toDetail...)
	send(m, "+", "enter")
	showsCommand(t, m, netJoinSudo)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], netJoinSudo) {
		t.Fatalf("commands %v", got)
	}
	if len(b.actions()) != 0 {
		t.Fatalf("the service was called directly: %v", b.actions())
	}
	containsDialog(t, m, "Roll it out now?")
}

func TestNetworkJoinRefusedByTheServiceShowsItsReason(t *testing.T) {
	m, b := netModel(t, "none")
	b.errs = map[string]error{"netjoin:demo-stack/app": errors.New("the service cannot join the proxy network: it uses network_mode: host")}
	send(m, "+", "enter", "y")
	if toldFailure(m) == "" || !strings.Contains(toldFailure(m), "network_mode: host") || m.modal != nil {
		t.Fatalf("failure %q modal %v", toldFailure(m), m.modal != nil)
	}
}

func TestNetworkLeaveNamesTheDisconnectAndShowsTheLines(t *testing.T) {
	m, b := netModel(t, "file")
	send(m, "E")
	containsDialog(t, m, "End the join of the stack demo-stack to its proxy network?", "disconnected from the network immediately")
	send(m, "n")
	if len(b.actions()) != 0 {
		t.Fatalf("ended without the confirmation: %v", b.actions())
	}
	send(m, "E", "y")
	if got := b.actions(); !slices.Equal(got, []string{"netleave:demo-stack"}) {
		t.Fatalf("calls %v", got)
	}
	containsDialog(t, m, "disconnected from the network", "merge these lines into it", "- "+demoNetwork, "Left behind: the container proxy-1")
	send(m, "esc")
	contains(t, m, "No join")
}

func TestNetworkLeaveWithoutRootRunsTheCommandThroughSudo(t *testing.T) {
	b := networkBackend(networkStates["file"])()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 80)
	f.report = netReport("none", `,"lines":"services:\n  app:\n"`)
	send(m, toDetail...)
	send(m, "E")
	showsCommand(t, m, netLeaveSudo)
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], netLeaveSudo) {
		t.Fatalf("commands %v", got)
	}
	containsDialog(t, m, "disconnected from the network", "app:")
}

func TestNetworkAdoptTakesOverTheJoinOfTheComposeFile(t *testing.T) {
	m, b := netModel(t, "compose")
	send(m, "a")
	containsDialog(t, m, "Keep the join of the service app of the stack demo-stack as the file of Qatlas Host too?", "Remove its lines yourself")
	send(m, "y")
	if got := b.actions(); !slices.Equal(got, []string{"netadopt:demo-stack/app"}) {
		t.Fatalf("calls %v", got)
	}
	containsFlat(t, m, "Remove the lines from the compose file yourself")
}

func TestNetworkAdoptAsksWhichServiceWhereSeveralJoin(t *testing.T) {
	res := networkStates["compose"]
	res.Services = []string{"app", "worker"}
	b := networkBackend(res)()
	m := newTestModel(t, i18n.English, b, wideWidth, 80)
	m.euid = func() int { return 0 }
	send(m, toDetail...)
	send(m, "a")
	contains(t, m, "Keep the join", "app", "worker")
	send(m, "down", "enter")
	containsDialog(t, m, "service worker of the stack")
	send(m, "y")
	if got := b.actions(); !slices.Equal(got, []string{"netadopt:demo-stack/worker"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestNetworkAdoptWithoutRootRunsTheCommandThroughSudo(t *testing.T) {
	b := networkBackend(networkStates["compose"])()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 80)
	f.report = netReport("compose", "")
	send(m, toDetail...)
	send(m, "a")
	showsCommand(t, m, netAdoptSudo)
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], netAdoptSudo) {
		t.Fatalf("commands %v", got)
	}
}

func TestNetworkChangesAreInGerman(t *testing.T) {
	m := newTestModel(t, i18n.German, networkBackend(networkStates["file"])(), wideWidth, 80)
	m.euid = func() int { return 0 }
	send(m, toDetail...)
	send(m, "E")
	containsDialog(t, m, "Den Beitritt des Stacks demo-stack zu seinem Proxy-Netz beenden?", "sofort vom Netz getrennt")
}

func TestGoldenNetworkJoinChoice(t *testing.T) {
	goldenScreens(t, "detail.network.pick", 24, networkBackend(networkStates["none"]), "enter", "+")
}

func TestGoldenNetworkLeaveQuestion(t *testing.T) {
	goldenScreens(t, "detail.network.leave", 24, networkBackend(networkStates["file"]), "enter", "E")
}

func TestGoldenNetworkKeys(t *testing.T) {
	goldenScreens(t, "keys.detail.network", detailRows, networkBackend(networkStates["file"]), "enter", "k")
}

// Where two services join, the end of a join asks which, and the question names the routes that stop answering.
func TestNetworkLeaveOfOneOfTwoServicesNamesItsRoutes(t *testing.T) {
	res := networkStates["file"]
	res.Services = []string{"api", "app"}
	res.Routes = []control.NetworkRoute{{Service: "app", Domain: "www.example.test"}, {Service: "api", Domain: "api.example.test"}}
	b := networkBackend(res)()
	m := newTestModel(t, i18n.English, b, wideWidth, 80)
	m.euid = func() int { return 0 }
	send(m, toDetail...)
	send(m, "E")
	contains(t, m, "all services", "api", "app")
	send(m, "down", "enter")
	containsDialog(t, m, "End the join of the service api of the stack demo-stack", "stay joined", "api.example.test")
	if strings.Contains(m.render(), "www.example.test") {
		t.Fatalf("the question names the route of another service:\n%s", m.render())
	}
	send(m, "y")
	if got := b.actions(); !slices.Equal(got, []string{"netleave:demo-stack/api"}) {
		t.Fatalf("calls %v", got)
	}
}
