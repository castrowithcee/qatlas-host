package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func goldenControl(t *testing.T, prefix string, rows int, hosts func() *fakeHosts, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := controlModel(t, lang, hosts(), width, rows)
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, width, rows)
				noLeak(t, screen, hiddenA, hiddenB)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenControlList(t *testing.T) { goldenControl(t, "control.list", goldenRows+6, demoHosts) }

func TestGoldenControlHost(t *testing.T) { goldenControl(t, "control.host", 44, demoHosts, "enter") }

func TestGoldenControlHostUnreachable(t *testing.T) {
	goldenControl(t, "control.host.unreachable", 44, demoHosts, "down", "enter")
}

func TestGoldenControlEmpty(t *testing.T) {
	goldenControl(t, "control.empty", goldenRows, func() *fakeHosts { return &fakeHosts{res: controlOnly()} })
}

// controlOnly is an answer with the area on and no host.
func controlOnly() control.HostsResult { return control.HostsResult{AreaOn: true} }

func TestGoldenControlHostProposals(t *testing.T) {
	goldenControl(t, "control.host.proposals", 44, demoProposeHosts, "enter", "end")
}

func TestGoldenControlHostRoleRead(t *testing.T) {
	goldenControl(t, "control.host.proposals.read", 44, demoHosts, "enter", "end")
}

func TestGoldenControlHostProposalsUnsupported(t *testing.T) {
	goldenControl(t, "control.host.proposals.unsupported", 44, func() *fakeHosts {
		h := demoProposeHosts()
		h.listErr = &control.Error{Code: control.CodeCoupledUnsupported, Message: "unsupported"}
		return h
	}, "enter", "end")
}

func TestGoldenControlProposeForms(t *testing.T) {
	for name, key := range map[string]string{"updates": "u", "recipe": "p", "service": "ctrl+r", "withdraw": "x"} {
		goldenControl(t, "control.propose."+name, 30, demoProposeHosts, "enter", key)
	}
}

func TestGoldenControlProposeAsk(t *testing.T) {
	goldenControl(t, "control.propose.ask", 44, demoProposeHosts, "enter", "u", "f2")
}
