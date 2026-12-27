package tui

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// softwareOpen opens the Software area of a person without root on invented recipes and routes and runs steps.
func softwareOpen(steps func(*testing.T, *Model)) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		m.sw.src = demoSoftware(t)
		data := demoRoutes(t)
		m.sw.rt.src = func(context.Context) (routeRead, error) { return data, nil }
		r := hostchange.NewRegistry()
		host := hostchange.RecipeHost{Env: pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\nVERSION_CODENAME=bookworm\n")}}},
			Recipes: softwareRegistry(t)}
		if err := hostchange.RegisterRecipeActions(r, host); err != nil {
			t.Fatal(err)
		}
		m.hostReg = r
		send(m, "go:software")
		steps(t, m)
	}
}

// markedLabels opens the Routes page on the labels that offer a route.
func markedLabels(t *testing.T, m *Model) {
	send(m, "tab:software/routes")
	markLabels(t, m, "legacy.example.org")
}

// withRoutePage gives the Routes page its routes from labels, with one that does not work marked.
func withRoutePage(cases []screenCase) []screenCase {
	for i, c := range cases {
		if c.id == "software/routes" {
			cases[i].open = softwareOpen(markedLabels)
		}
	}
	return cases
}

// hostDialogCases are the dialogs and forms of the recipes and routes, the addresses, the SSH port and the anomalies.
// Every service call and root command behind them is a fake.
func hostDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.recipe", window: true, open: softwareOpen(func(t *testing.T, m *Model) {
			markRecipe(t, m, recipes.TestRecipeName)
			send(m, "I")
		})},
		{id: "title:title.changedbyhand", window: true, open: softwareOpen(func(_ *testing.T, m *Model) {
			m.offerReplace(hostAsk{id: hostchange.ActionRecipeConfigure, args: []string{recipes.TestRecipeName}},
				hostReport{Result: hostchange.ResultRefused, ChangedFiles: []hostchange.FileChange{{Path: "/etc/demo/demo.conf",
					Version: "0123456789abcdef0123456789abcdef", Diff: []string{"-mine = 1", "+theirs = 2"}}}})
		})},
		{id: "title:title.route", window: true, open: softwareOpen(func(t *testing.T, m *Model) {
			markedLabels(t, m)
			drain(m, m.addRouteInstead())
		})},
		{id: "title:title.netshowdomain", window: true, open: func(_ *testing.T, m *Model) {
			personHost(m)
			m.now = func() time.Time { return netNow }
			m.ts.nw.src = func(context.Context) (netshow.Report, error) { return demoNetReport(), nil }
			m.ts.nw.page = netAddresses
			drain(m, m.enter(areaNetwork))
			send(m, "n")
		}},
		{id: "title:title.sshport", window: true, open: func(_ *testing.T, m *Model) {
			personHost(m)
			m.root = (&fakeRoot{reports: func(argv []string) string {
				if slices.Contains(argv, "ssh") {
					return sshPortJSON(`"22"`, true, 0)
				}
				return appliedReport(hostchange.ActionSSHHarden)
			}}).hook()
			send(m, "tab:security/ssh", "R", "n")
		}},
		{id: "title:title.known", window: true, open: func(t *testing.T, m *Model) {
			personHost(m)
			m.hostProps = demoAnomalies(t)
			send(m, "tab:security/anomalies", "down", "down", "M")
		}},
		{id: "title:title.anoclear", window: true, open: anomaliesOpen("down", "x")},
		{id: "title:title.anoaccept", window: true, open: anomaliesOpen("down", "down", "down", "M")},
		{id: "title:title.anocheck", window: true, open: anomaliesOpen("G")},
		{id: "title:title.anoreaction", window: true, open: anomaliesOpen("e")},
		{id: "title:title.anofiles", window: true, open: func(t *testing.T, m *Model) {
			personHost(m)
			m.hostProps = demoFiles(t)
			send(m, "tab:security/anomalies", "F")
		}},
	}
}

// watchDialogCases are the forms and questions of the alerts, the container metrics, the logs, the host key and the
// self-update.
func watchDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.resources", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toResources(m, demoResources(t))
			send(m, "enter")
		})},
		{id: "title:title.resask", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toResources(m, demoResources(t))
			send(m, "enter")
			send(m, clearAndType(2, "90")...)
			send(m, "ctrl+s")
		})},
		{id: "title:title.metrics", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toMetricsField(t, m, oneService(), "system")
			send(m, "backspace", "backspace", "d")
			send(m, "ctrl+s")
		})},
		{id: "title:title.logsfilter", window: true, open: systemOpen(func(t *testing.T, m *Model) { logsGoldenSteps("R", "enter", "f")(t, m) })},
		{id: "title:title.rekey", window: true, backend: foldersBackend, open: func(t *testing.T, m *Model) {
			rootHost(m)
			m.backend.(*fakeBackend).probe = changedProbe()
			send(m, "go:stacks")
			onFolder(t, m, stackDir)
			send(m, "H", "y", "y")
		}},
		{id: "title:title.remote", window: true, backend: func() *fakeBackend { return remoteBackend(cmpDiff) }, open: dialog(seq(toFolders, keys("up", "up", "A"))...)},
		{id: "title:title.selfupdate", window: true, open: func(_ *testing.T, m *Model) {
			personHost(m)
			m.selfCheck = func(context.Context) (SelfUpdateStatus, error) {
				return SelfUpdateStatus{Installed: "1.2.0", Latest: "1.3.0", Available: true}, nil
			}
			send(m, "U")
		}},
		{id: "title:title.releasehint", window: true, open: func(_ *testing.T, m *Model) {
			personHost(m)
			m.rel = releaseState{version: "v1.2.3", latest: "v1.3.0", checked: true}
			m.prefs.ReleaseCheck = true
			m.selfCheck = func(context.Context) (SelfUpdateStatus, error) {
				return SelfUpdateStatus{Installed: "v1.2.3", Latest: "v1.3.0", Available: true}, nil
			}
			m.beforeInstall(func() tea.Cmd { return nil }, nil)
		}},
		{id: "title:title.quit", window: true, backend: settingsBackend, open: dialog(seq(toSecretForm, typed("SERVICE_TOKEN"), keys("esc", "ctrl+c"))...)},
	}
}

// proposalDialogCases are the questions and forms of approving and rejecting the proposals of the deploy service,
// as root: the service answers from its fake.
func proposalDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.propapprove", window: true, backend: approveBackend, open: dialogAsRoot("go:proposals", "enter", "y")},
		{id: "title:title.batchapprove", window: true, backend: kindsBackend, open: dialogAsRoot("go:proposals", "space", "y")},
		{id: "title:title.batchreject", window: true, backend: kindsBackend, open: dialogAsRoot("go:proposals", "space", "x", "ctrl+s")},
		{id: "title:title.batchresult", window: true, backend: kindsBackend, open: func(_ *testing.T, m *Model) {
			rootHost(m)
			m.root = (&fakeRoot{root: true, report: `{"id":"p-0001"}`}).hook()
			send(m, "go:proposals", "space", "y", "y")
		}},
		{id: "title:title.propfilter", window: true, backend: approveBackend, open: dialog("go:inbox", "f")},
		{id: "title:title.propreject", window: true, backend: approveBackend, open: dialogAsRoot("go:proposals", "enter", "x")},
		{id: "title:title.propsecrets", window: true, backend: channelBackend,
			open: dialogAsRoot(seq(keys("go:proposals"), slices.Repeat(keys("down"), channelHookRow), keys("enter", "y"))...)},
	}
}

// anomaliesOpen opens the Unusual activity page on invented findings as a person without root and presses keys.
func anomaliesOpen(keys ...string) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		m.hostProps = demoFindings(t)
		send(m, append([]string{"tab:security/anomalies"}, keys...)...)
	}
}

// withWatch gives the Unusual activity page and the Overview the invented findings of the security watch.
func withWatch(cases []screenCase) []screenCase {
	for i := range cases {
		switch cases[i].id {
		case "security/anomalies":
			cases[i].open = func(t *testing.T, m *Model) {
				personHost(m)
				m.hostProps = demoMeasures(t)
				send(m, "tab:security/anomalies")
			}
		case "overview/overview":
			cases[i].open = func(t *testing.T, m *Model) {
				personHost(m)
				m.hostProps = demoFindings(t)
				send(m, "go:system", "go:overview")
			}
		}
	}
	return cases
}
