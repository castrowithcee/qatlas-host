package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoFiles is demoAnomalies with two groups of changed system files, one of them with more files than are named.
func demoFiles(t *testing.T) *fakeAnomalies {
	t.Helper()
	h := demoAnomalies(t)
	h.res.FileGroups = []control.HostFileGroup{
		{ID: "g3", Folder: "/etc", Kind: "changed", Count: 2, Since: at(30, 9, 45), Files: []control.HostFileChange{
			{ID: "f12", Path: "/etc/hosts", Since: at(30, 9, 45)}, {ID: "f13", Path: "/etc/demo.conf", Since: at(30, 9, 45)}}},
		{ID: "g4", Folder: "/usr/local/bin", Kind: "new", Count: 7, Since: at(29, 2, 0), Files: []control.HostFileChange{
			{ID: "f14", Path: "/usr/local/bin/demo-tool", Since: at(29, 2, 0)}}},
	}
	h.res.FileCheck = &control.HostFileCheck{Started: at(30, 3, 30), Finished: at(30, 3, 40), Outcome: "complete", Compared: 4321, Explained: 12,
		Open: 9}
	return h
}

func TestAnomaliesShowGroupsOfSystemFilesAndTheirFiles(t *testing.T) {
	m, _ := anomaliesModel(t, i18n.English, 1000, demoFiles(t))
	screen := flat(m.render())
	for _, w := range []string{"changed system files", "/etc (2 files)", "/etc/hosts", "new system files", "and 6 more files", "4321 files compared, 12 changes explained"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, m.render())
		}
	}
}

func TestAnomaliesAcceptAGroupAndAFileAndStartTheCheck(t *testing.T) {
	m, f := anomaliesModel(t, i18n.English, 1000, demoFiles(t))
	f.report = `{"accepted":"g3","files":2}`
	send(m, "down", "M")
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost host security accept g3 --output json") {
		t.Fatalf("no question for the group:\n%s", m.render())
	}
	send(m, "y")
	f.report = `{"accepted":"f12","files":1}`
	send(m, "down", "M")
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost host security accept f12 --output json") {
		t.Fatalf("no question for the file:\n%s", m.render())
	}
	send(m, "y")
	f.report = `{"state":"started","note":"it runs"}`
	send(m, "F", "y")
	for _, want := range [][]string{{"host", "security", "accept", "g3", "--output", "json"}, {"host", "security", "accept", "f12", "--output", "json"},
		{"host", "security", "check-files", "--output", "json"}} {
		if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
			t.Fatalf("requests %v, want one with %q", f.reqs, want)
		}
	}
	if !strings.Contains(flat(m.render()), "The check was started.") {
		t.Fatalf("no answer for the check:\n%s", m.render())
	}
}

func TestAnomaliesSayHowTheLookForSystemFilesWent(t *testing.T) {
	for want, c := range map[string]*control.HostFileCheck{
		"cannot be read":              {Unreadable: true},
		"are not checked yet":         {},
		"runs since":                  {Outcome: "started", Started: at(30, 3, 0)},
		"AIDE is missing":             {Outcome: "failed", Reason: "aide", Finished: at(30, 3, 0)},
		"system files is incomplete.": {Outcome: "incomplete", Reason: "unread", Finished: at(30, 3, 0)},
		"84 hours ago":                {Outcome: "complete", Finished: at(27, 3, 0), Stale: true, AgeSeconds: 84 * 3600},
	} {
		h := demoFiles(t)
		h.res.FileCheck = c
		m, _ := anomaliesModel(t, i18n.English, 1000, h)
		if !strings.Contains(flat(m.render()), want) {
			t.Errorf("the page lacks %q:\n%s", want, m.render())
		}
	}
}

func TestGoldenSecurityFiles(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.hostProps = demoFiles(t)
				send(m, "tab:security/anomalies", "down")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "security.files."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
