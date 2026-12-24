package tui

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// fakeRuns are the recorded runs of a fakeBackend: runs answers for all stacks, runsOf for the runs of one.
type fakeRuns struct {
	runsOf map[string]control.RunsResult
}

func (f *fakeBackend) Runs(_ context.Context, stack string) (control.RunsResult, error) {
	f.count("runs")
	if res, ok := f.runsOf[stack]; ok {
		f.count("runs:" + stack)
		return res, nil
	}
	return f.runs, nil
}

// fleetSize is the number of stacks a host must carry.
const fleetSize = 1000

// fleetFolder is the stack folder of a fleet.
const fleetFolder = "/srv/example/stacks"

func fleetName(i int) string { return fmt.Sprintf("customer-shop-%04d", i) }

// fleetRunsListed is how many of the stacks have their runs in the answer for all stacks, which does not hold more.
const fleetRunsListed = 900

// fleetBackend is a host with fleetSize stacks, each with one container, an update, a warning, uncommitted changes and
// two runs.
func fleetBackend() *fakeBackend {
	b := &fakeBackend{errs: map[string]error{}, fakeRuns: fakeRuns{runsOf: map[string]control.RunsResult{}}}
	b.status = control.StatusResult{Version: "9.9.9", StartedAt: at(27, 8, 0), Engine: control.EngineStatus{LastPoll: at(30, 14, 30),
		Sources: []control.SourceStatus{{ID: "main", Path: fleetFolder, Kind: control.SourceKindRemote, URL: "https://git.example.invalid/stacks", LastPoll: at(30, 14, 30)}}}}
	folder := control.SourceFolderChanges{ID: "main", Path: fleetFolder, Head: commitA}
	b.changes = map[string][]control.SourceChange{}
	for i := range fleetSize {
		name, day := fleetName(i), at(28, 23, 59).Add(-time.Duration(i)*time.Minute)
		b.status.Engine.Stacks = append(b.status.Engine.Stacks, control.StackStatus{Name: name, Source: "main", Deployed: commitA,
			LastRun: "succeeded", LastRunAt: day, Findings: []control.FindingInfo{}})
		b.stacks.Stacks = append(b.stacks.Stacks, control.StackInfo{Name: name, Folder: name, Source: "main", SourceDir: fleetFolder,
			Update: "manual", Ceiling: "minor", Images: []control.ImageInfo{{Service: "web", Image: "example/web", Var: "WEB_VERSION", Version: "1.4.2"}}})
		b.check.Stacks = append(b.check.Stacks, control.StackReport{Stack: name, Findings: []control.CheckFinding{
			{Stack: name, Rule: "tracked-data", Severity: "warning"}}})
		b.updates.Stacks = append(b.updates.Stacks, control.StackUpdates{Name: name, Update: "manual", Checked: at(30, 3, 5),
			Items: []control.UpdateInfo{{Variable: "WEB_VERSION", Image: "example/web", Current: "1.4.2", Selected: "1.5.0", Status: "update"}}})
		b.containers.Groups = append(b.containers.Groups, control.ContainerGroup{Kind: control.ContainerKindOwn, Name: name,
			Containers: []control.ContainerSummary{{Name: name + "-web-1", Image: "example/web:1.4.2", State: control.ContainerOK, EngineState: "running", UptimeSeconds: 7200}}})
		var own control.RunsResult
		for r := range 2 {
			own.Runs = append(own.Runs, control.RunInfo{ID: fmt.Sprintf("%s-%04d%04d", day.AddDate(0, 0, -r).Format(runIDLayout), r, i), Stack: name,
				Started: day.AddDate(0, 0, -r), Trigger: "update", DurationMS: 9000, Result: "succeeded"})
		}
		b.runsOf[name] = own
		if i < fleetRunsListed {
			b.runs.Runs = append(b.runs.Runs, own.Runs...)
		}
		folder.Groups = append(folder.Groups, control.SourceChangeGroup{Stacks: []string{name}, Ready: true, State: "s",
			Files: []control.SourceChange{{Path: name + "/compose.yaml"}}})
	}
	b.runs.More = true
	b.allChanges = map[string]control.SourceChangesAllResult{control.EngineSystem: {Folders: []control.SourceFolderChanges{folder}}}
	return b
}

// fleetModel shows a host with fleetSize stacks, routes and domains.
func fleetModel(t *testing.T) (*Model, *fakeBackend) {
	t.Helper()
	b := fleetBackend()
	m := newTestModel(t, i18n.English, b, 160, 50)
	var data routeRead
	var rep netshow.Report
	for i := range fleetSize {
		domain := fleetName(i) + ".example.org"
		data.routes = append(data.routes, routes.Route{Domain: domain, Cert: routes.CertACME,
			Target: routes.Target{Kind: routes.KindStack, Stack: fleetName(i), Service: "web", Port: 8080}})
		rep.Domains = append(rep.Domains, netshow.Domain{Name: domain, Sources: []string{netshow.SourceManual}, DNS: netshow.DNSNone})
	}
	m.sw.rt.src = func(context.Context) (routeRead, error) { return data, nil }
	m.ts.nw.src = func(context.Context) (netshow.Report, error) { return rep, nil }
	drain(m, m.readNetShow())
	drain(m, m.readContainers())
	return m, b
}
