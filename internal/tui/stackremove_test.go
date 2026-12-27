package tui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const removeFingerprint = "0123456789abcdef"

// removePlan is the plan of removing demo-stack, which has one port that can be closed and one that stays open.
func removePlan(stack string) stackRemovePlan {
	return stackRemovePlan{
		StackRemovePlan: control.StackRemovePlan{Stack: stack, Listed: true, Source: "/srv/stacks", Folder: "/srv/stacks/" + stack,
			Containers: []string{stack + "-app-1"}, Volumes: []string{stack + "_data"}, Settings: "." + stack + ".qhost.yaml",
			Changes: []control.StackRemoveChange{{Path: stack + "/notes.txt", Kind: "modified"}},
			Keeps:   []control.StackRemoveKept{{Kind: control.StackKeptRuns, Reason: "the runs stay"}, {Kind: control.StackKeptVolume, Name: "media", Reason: "the volume is external"}},
			Blocked: []string{}, Fingerprint: removeFingerprint},
		Routes:        []string{"shop.example.test"},
		FirewallPorts: []stackRemovePort{{Port: 8080, Protocol: "tcp", Closable: true}, {Port: 443, Protocol: "tcp", Reason: "also published by stack other"}},
	}
}

func removeReports(t *testing.T, plan stackRemovePlan, result control.StackRemoveResult) func([]string) string {
	t.Helper()
	return func(argv []string) string {
		v := any(result)
		if slices.Contains(argv, "--plan") {
			v = plan
		}
		out, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
}

func removeModel(t *testing.T, lang i18n.Lang, plan stackRemovePlan, result control.StackRemoveResult) (*Model, *fakeRoot) {
	t.Helper()
	m, f := sudoDetailModel(t, lang, demoBackend(), wideWidth, 40)
	f.reports = removeReports(t, plan, result)
	return m, f
}

func TestStackRemoveReadsThePlanThenAsksTheNameAndThePorts(t *testing.T) {
	result := control.StackRemoveResult{Stack: "demo-stack", Complete: true, Commit: "abcdef0123456789", Parts: []control.StackRemovePart{}}
	m, f := removeModel(t, i18n.English, removePlan("demo-stack"), result)
	send(m, "Z")
	showsCommand(t, m, []string{"stack", "remove", "--plan", "--output", "json", "--", "demo-stack"})
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	contains(t, m, "Remove the stack demo-stack for good?", "demo-stack-app-1", "demo-stack_data", "shop.example.test",
		"modified demo-stack/notes.txt", "the runs with their logs", "volume media: the volume is external", "8080/tcp: stays open unless", "443/tcp: stays open, also published")
	send(m, "y")
	if m.set.form == nil || m.set.form.kind != formStackRemove {
		t.Fatalf("no form for the name:\n%s", m.render())
	}
	contains(t, m, "Name of the stack", "8080/tcp")
	send(m, typed("demo")...)
	send(m, "ctrl+s")
	contains(t, m, "This is not the name of the stack.")
	if len(commandsOf(f)) != 1 {
		t.Fatalf("the removal ran without the exact name: %v", commandsOf(f))
	}
	send(m, typed("-stack")...)
	send(m, "tab", "pick:next", "ctrl+s")
	args := []string{"stack", "remove", "--confirm-stack", "demo-stack", "--fingerprint", removeFingerprint, "--close-port", "8080/tcp",
		"--output", "json", "--", "demo-stack"}
	showsCommand(t, m, args)
	contains(t, m, "Remove the stack demo-stack for good, with its data?", "Closes port 8080/tcp")
	send(m, "y")
	if got := commandsOf(f); len(got) != 2 || !slices.Equal(got[1], args) {
		t.Fatalf("commands %v", got)
	}
	contains(t, m, "The stack demo-stack is removed.")
}

func TestStackRemoveKeepsPortsOpenByDefault(t *testing.T) {
	m, f := removeModel(t, i18n.English, removePlan("demo-stack"), control.StackRemoveResult{Stack: "demo-stack", Complete: true})
	send(m, "Z", "y", "y")
	send(m, typed("demo-stack")...)
	send(m, "ctrl+s")
	want := []string{"stack", "remove", "--confirm-stack", "demo-stack", "--fingerprint", removeFingerprint, "--output", "json", "--", "demo-stack"}
	showsCommand(t, m, want)
	send(m, "y")
	if got := commandsOf(f); len(got) != 2 || !slices.Equal(got[1], want) {
		t.Fatalf("commands %v", got)
	}
}

func TestStackRemoveShowsWhyItIsBlockedAndOffersNothing(t *testing.T) {
	plan := removePlan("demo-stack")
	plan.Blocked = []string{"a run of the stack is under way"}
	m, f := removeModel(t, i18n.English, plan, control.StackRemoveResult{})
	send(m, "Z", "y")
	contains(t, m, "cannot be removed now", "a run of the stack is under way")
	send(m, "y", "enter")
	if m.set.form != nil || len(commandsOf(f)) != 1 {
		t.Fatalf("a blocked removal went on: %v", commandsOf(f))
	}
}

func TestStackRemoveNamesTheOpenPartsAndOffersTheSameWayAgain(t *testing.T) {
	result := control.StackRemoveResult{Stack: "demo-stack", Parts: []control.StackRemovePart{
		{Part: control.StackPartRoute, State: control.StackPartFailed, Detail: "shop.example.test: busy"}}}
	m, f := removeModel(t, i18n.English, removePlan("demo-stack"), result)
	send(m, "Z", "y", "y")
	send(m, typed("demo-stack")...)
	send(m, "ctrl+s")
	f.runErr = errors.New("exit status 1") // the command prints the parts and fails
	send(m, "y")
	contains(t, m, "is not completely removed", "route (shop.example.test: busy)", "Run the removal again?")
	send(m, "y")
	showsCommand(t, m, []string{"stack", "remove", "--plan", "--output", "json", "--", "demo-stack"})
	if len(commandsOf(f)) != 2 {
		t.Fatalf("the removal ran again without a question: %v", commandsOf(f))
	}
}

func TestStackRemoveIsOfferedForARemovedStackAndRefusedForARootlessEngine(t *testing.T) {
	m, f := removeModel(t, i18n.English, removePlan("old-tool"), control.StackRemoveResult{})
	send(m, "down", "down")
	send(m, "Z")
	showsCommand(t, m, []string{"stack", "remove", "--plan", "--output", "json", "--", "old-tool"})
	if len(f.reqs) != 0 {
		t.Fatalf("ran before the answer: %+v", f.reqs)
	}
}

func TestStackRemoveIsRefusedForARootlessEngine(t *testing.T) {
	m, f := removeModel(t, i18n.English, removePlan("demo-stack"), control.StackRemoveResult{})
	id, _ := m.list.Selected()
	r := m.rows[id]
	r.engine = "alice"
	m.rows[id] = r
	contains(t, m, "demo-stack")
	send(m, "Z")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(shown(m), "Only stacks of the system engine can be removed") {
		t.Fatalf("not refused:\n%s", m.render())
	}
}

func TestStackRemoveIsGermanToo(t *testing.T) {
	m, _ := removeModel(t, i18n.German, removePlan("demo-stack"), control.StackRemoveResult{})
	send(m, "Z", "y")
	contains(t, m, "Den Stack demo-stack endgültig entfernen?", "Wird entfernt:", "Bleibt:", "die Läufe mit ihren Logs")
	send(m, "y")
	contains(t, m, "Name des Stacks")
}
