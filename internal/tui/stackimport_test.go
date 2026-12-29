package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	importFile       = "/home/ada/demo-stack.tar.age"
	importPassphrase = "abcd-efgh-ijkl-mnop-qrst-uvwx-yz23-4567"
)

// The previews of the fake backends by backend, and what they were asked for.
var fakeImports = struct {
	sync.Mutex
	res   map[*fakeBackend]stackimport.Preview
	err   map[*fakeBackend]error
	asked map[*fakeBackend][]string
	// engine is the engine the interface named for the preview.
	engine map[*fakeBackend]string
}{res: map[*fakeBackend]stackimport.Preview{}, err: map[*fakeBackend]error{}, asked: map[*fakeBackend][]string{}, engine: map[*fakeBackend]string{}}

func (f *fakeBackend) StackImportPreview(ctx context.Context, file, passphrase, folder, into string) (stackimport.Preview, error) {
	fakeImports.Lock()
	defer fakeImports.Unlock()
	fakeImports.engine[f] = EngineOf(ctx)
	fakeImports.asked[f] = []string{file, passphrase, folder, into}
	return fakeImports.res[f], fakeImports.err[f]
}

func importBackend(p stackimport.Preview, err error) func() *fakeBackend {
	return func() *fakeBackend {
		b := emptyHost()
		fakeImports.Lock()
		fakeImports.res[b], fakeImports.err[b] = p, err
		fakeImports.Unlock()
		return b
	}
}

// importPreviewOK is the preview of a stack that may do much on the host and is not blocked.
func importPreviewOK() stackimport.Preview {
	return stackimport.Preview{File: importFile, SHA256: strings.Repeat("ab", 32), Size: 5 << 20, Folder: "/srv/demo-stack", Stack: "demo-stack",
		Created: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC), Version: "v1.2.3", Architecture: "amd64", Stopped: true, Bytes: 12 << 20,
		Folders: []string{"data"}, Volumes: []stackarchive.Volume{{Key: "db", Name: "demo-stack_db"}, {Key: "cache", Name: "demo-stack_cache", Missing: true}},
		Dumps:      []stackimport.Dump{{Service: "db", Kind: "postgres", Load: true}, {Kind: "mysql", Reason: "qhost cannot load it into a database"}},
		Rights:     []stacks.HostRight{{Service: "web", Key: "privileged", Value: "true"}, {Service: "web", Key: "cap_add", Value: "NET_ADMIN"}},
		Mounts:     []stacks.HostMount{{Service: "web", Path: "/var/run/docker.sock", Socket: true}, {Service: "db", Path: "/etc/hosts", ReadOnly: true}},
		Commands:   []stackimport.Command{{Setting: "backup.command", Words: []string{"sh", "-c", "echo hi"}}},
		Images:     []stackimport.Image{{Image: "demo/web:1.2", State: control.ImageLocal}, {Image: "demo/db:9", State: control.ImageOther}},
		Warnings:   []stackarchive.Issue{{Code: "x", Reason: "a webhook calls this stack", Items: []string{"hook-1"}}},
		Routes:     []stackimport.Route{{Domain: "demo.example.org", Service: "web", Port: 80, Cert: "acme", Outcome: stackimport.Outcome{State: stackimport.StateSetUp}, DNS: netshow.DNSElsewhere, Addresses: []string{"192.0.2.9"}}},
		Ports:      []stackimport.Port{{Service: "web", Port: 8080, Open: true, Reason: "demo site", Outcome: stackimport.Outcome{State: stackimport.StateSetUp}}},
		NotChecked: []control.StackMoveUnchecked{{What: "files", Reason: "too many files"}}, HostChecked: true}
}

func importBlocked() stackimport.Preview {
	p := importPreviewOK()
	p.Blocks = []control.StackMoveIssue{{Code: control.StackImportNameTaken, Reason: "a stack named demo-stack exists", Fix: "x", Items: []string{"demo-stack"}},
		{Code: "future-code", Reason: "the words of the service", Fix: "do what it says"}}
	return p
}

// stackImportModel is the Stacks page of an empty host, run as the user ada without root, with the form of the import open.
func stackImportModel(t *testing.T, lang i18n.Lang, b *fakeBackend) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, b, pageWidth, 40)
	m.euid = func() int { return 1000 }
	f := &fakeRoot{report: appliedReport(hostchange.ActionStackImport)}
	m.root = f.hook()
	send(m, "Q")
	return m, f
}

func fillImportForm(m *Model, folder string) {
	send(m, seq(typed(importFile), keys("tab"), typed(importPassphrase), keys("tab"), typed(folder), keys("ctrl+s"))...)
}

func TestStackImportFormNeedsFileAndPassphrase(t *testing.T) {
	m, _ := stackImportModel(t, i18n.English, importBackend(importPreviewOK(), nil)())
	if m.set.form == nil || m.set.form.kind != formStackImport {
		t.Fatalf("the key does not open the form on an empty page:\n%s", m.render())
	}
	send(m, "ctrl+s")
	if screen := flat(m.render()); m.set.form == nil || strings.Count(screen, "required") < 2 && !strings.Contains(screen, "must") {
		t.Fatalf("the empty form went on:\n%s", screen)
	}
	send(m, seq(typed("relative.tar.age"), keys("tab"), typed("x"), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal != nil || !strings.Contains(screen, "absolute path") {
		t.Fatalf("a relative file went on:\n%s", screen)
	}
}

func TestStackImportKeepsAFailureInTheForm(t *testing.T) {
	b := importBackend(stackimport.Preview{}, stackarchive.ErrPassphrase)()
	m, _ := stackImportModel(t, i18n.English, b)
	fillImportForm(m, "")
	if screen := flat(m.render()); m.set.form == nil || m.modal != nil || !strings.Contains(screen, "does not open the archive") || strings.Contains(screen, importPassphrase) {
		t.Fatalf("the failure is not kept in the form:\n%s", screen)
	}
	fakeImports.Lock()
	asked := fakeImports.asked[b]
	fakeImports.Unlock()
	if !slices.Equal(asked, []string{importFile, importPassphrase, "", ""}) {
		t.Fatalf("the preview was asked for %q", asked)
	}
	b = importBackend(stackimport.Preview{}, errors.New("permission denied"))()
	m, _ = stackImportModel(t, i18n.German, b)
	fillImportForm(m, "")
	if screen := flat(m.render()); m.set.form == nil || !strings.Contains(screen, "permission denied") || !strings.Contains(screen, "Nichts wurde geändert") {
		t.Fatalf("the failure is not shown in German:\n%s", screen)
	}
}

func TestStackImportBlockedPreviewOffersNoConfirmation(t *testing.T) {
	m, f := stackImportModel(t, i18n.English, importBackend(importBlocked(), nil)())
	fillImportForm(m, "/srv/other")
	screen := flat(m.render())
	for _, w := range []string{"cannot be imported yet", "What stands against the import (2)", "A stack of this name exists already", "the words of the service", "a stack named demo-stack exists"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the preview lacks %q:\n%s", w, screen)
		}
	}
	send(m, "y")
	if len(f.reqs) != 0 || m.modal == nil || !strings.Contains(flat(m.render()), "cannot be imported yet") {
		t.Fatalf("a blocked preview went on:\n%s", m.render())
	}
}

func TestStackImportPreviewShowsWhatTheStackMayDo(t *testing.T) {
	m, _ := stackImportModel(t, i18n.English, importBackend(importPreviewOK(), nil)())
	fillImportForm(m, "")
	var all string
	for range 6 {
		all += flat(m.render()) + "\n"
		send(m, "pgdown")
	}
	for _, w := range []string{"WARNING: What the stack may do on this host", "!! web: privileged true", "!! web mounts /var/run/docker.sock", "(read-only)",
		"The setting backup.command runs this command", "NOT for this architecture", "postgres db: loaded into the database", "Route demo.example.org to the service web: is set up", "points to 192.0.2.9",
		"Port 8080 of web, reason \"demo site\": is set up", "Notes of the export (1)", "Not checked, so the stack may do more than shown (1)"} {
		if !strings.Contains(all, w) {
			t.Errorf("the preview lacks %q:\n%s", w, all)
		}
	}
	if strings.Contains(all, importPassphrase) {
		t.Fatalf("the preview shows the passphrase:\n%s", all)
	}
}

func TestStackImportAsksTheActionWithItsArgsAndSecret(t *testing.T) {
	m, f := stackImportModel(t, i18n.English, importBackend(importPreviewOK(), nil)())
	fillImportForm(m, "")
	send(m, "y")
	screen := flat(m.render())
	if m.modal == nil || strings.Contains(screen, importPassphrase) || strings.Contains(screen, "deploy service is not set up") {
		t.Fatalf("the question is wrong:\n%s", screen)
	}
	send(m, "y")
	p := importPreviewOK()
	want := []string{hostchange.ActionStackImport, importFile, "/srv/demo-stack", p.SHA256}
	if len(f.bgs) != 1 {
		t.Fatalf("nothing ran: %v", f.bgs)
	}
	if got := f.lastArgs(t); !slices.Equal(got[len(got)-4:], want) || slices.Contains(got, hostchange.StackImportEnableDeploy) {
		t.Fatalf("arguments %q", got)
	}
	var in hostchange.StackImportInput
	if err := json.Unmarshal(f.stdins[0], &in); err != nil || in.Passphrase != importPassphrase {
		t.Fatalf("the standard input does not carry the passphrase: %v", err)
	}
	for _, req := range f.reqs {
		if bytes.ContainsFunc(req.Secret, func(r rune) bool { return r != 0 }) {
			t.Fatal("the input was not overwritten after the run")
		}
	}
	if strings.Contains(m.render(), importPassphrase) {
		t.Fatalf("the result shows the passphrase:\n%s", m.render())
	}
}

func TestStackImportWithoutServiceEnablesDeploy(t *testing.T) {
	p := importPreviewOK()
	p.HostChecked = false
	m, f := stackImportModel(t, i18n.English, importBackend(p, nil)())
	fillImportForm(m, "")
	if screen := flat(m.render()); !strings.Contains(screen, "The deploy service does not answer") {
		t.Fatalf("the preview does not name the missing service:\n%s", screen)
	}
	send(m, "y")
	if screen := flat(m.render()); !strings.Contains(screen, "deploy service is not set up yet") {
		t.Fatalf("the question does not say the service is set up first:\n%s", screen)
	}
	send(m, "y")
	if got := f.lastArgs(t); got[len(got)-1] != hostchange.StackImportEnableDeploy {
		t.Fatalf("arguments %q lack enable-deploy", got)
	}
}

func TestStackImportCancelDropsEverything(t *testing.T) {
	m, f := stackImportModel(t, i18n.German, importBackend(importPreviewOK(), nil)())
	fillImportForm(m, "")
	send(m, "n")
	if m.modal != nil || m.set.form != nil || len(f.reqs) != 0 || strings.Contains(m.render(), importPassphrase) {
		t.Fatalf("a cancelled preview left something:\n%s", m.render())
	}
}

func TestGoldenStackImportPreview(t *testing.T) {
	goldenScreens(t, "stacks.import.preview", 40, importBackend(importPreviewOK(), nil), seq(keys("Q"), typed(importFile), keys("tab"), typed(importPassphrase), keys("ctrl+s"))...)
}

func TestGoldenStackImportBlocked(t *testing.T) {
	goldenScreens(t, "stacks.import.blocked", 40, importBackend(importBlocked(), nil), seq(keys("Q"), typed(importFile), keys("tab"), typed(importPassphrase), keys("ctrl+s"))...)
}

func TestGoldenStackImportForm(t *testing.T) {
	goldenScreens(t, "stacks.import.form", settingsRows, emptyHost, "Q")
}
