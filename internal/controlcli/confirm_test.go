package controlcli

import (
	"encoding/json"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/clitext/asktest"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// confirmCase is a command line of 'control' with its standard input, and the commands of the backend that change something.
type confirmCase struct {
	args, stdin string
	want        string
}

// confirmCases has a command line for every command of the program for macOS that takes --confirm.
func confirmCases(t *testing.T) map[string]confirmCase {
	request, list := asktest.DeviceTexts(t)
	const at = " --host " + coupledName
	return map[string]confirmCase{
		"control rekey":                     {"rekey", "", control.ControlRekeyCommand},
		"control device propose":            {"device propose --role read --stdin", request, control.ControlDeviceProposeCommand},
		"control device import":             {"device import --stdin", list, control.ControlDeviceImportCommand},
		"control propose restart-service":   {"propose restart-service nginx.service" + at, "", control.ControlOrderCommand},
		"control propose updates":           {"propose updates" + at, "", control.ControlOrderCommand},
		"control propose recipe":            {"propose recipe tmux" + at, "", control.ControlOrderCommand},
		"control propose restart-stack":     {"propose restart-stack web" + at, "", control.ControlStackOrderCommand},
		"control propose update-stack":      {"propose update-stack web" + at, "", control.ControlStackOrderCommand},
		"control propose check-stack":       {"propose check-stack web" + at, "", control.ControlStackOrderCommand},
		"control propose restart-container": {"propose restart-container web web-db-1" + at, "", control.ControlStackOrderCommand},
		"control propose profile":           {"propose profile role --file -" + at, webProfile, control.ControlProfileProposeCommand},
	}
}

// confirmFake is an own control station whose coupled host permits everything.
func confirmFake() fakeBackend {
	b := allStackActions()
	b.own = true
	maps.Copy(b.answers, map[string]any{
		control.ControlPermissionsCommand: control.StationPermissionsResult{Groups: []control.StationPermission{{Group: "demo",
			Actions: []string{restartAction, upgradeAction, installAction}}}},
		control.ControlOrderCommand:         orderAnswer{control.StationOrderDone},
		control.ControlDeviceProposeCommand: control.DeviceProposeResult{Name: "laptop", Hosts: []control.DeviceHost{{Name: coupledName, State: control.DeviceNotProposed}}},
		control.ControlDeviceImportCommand:  control.DeviceImportResult{AreaOn: true, Hosts: []control.DeviceImportHost{{Name: coupledName, Outcome: control.DeviceHostNew}}},
	})
	return b
}

// didOf are the commands that b was asked and that change something: an order, a swap of the key, or one with confirm.
func didOf(b fakeBackend) string {
	var out []string
	for _, line := range *b.asked {
		command, raw, _ := strings.Cut(line, " ")
		var a struct{ Confirm bool }
		_ = json.Unmarshal([]byte(raw), &a)
		if a.Confirm || slices.Contains([]string{control.ControlOrderCommand, control.ControlStackOrderCommand, control.ControlRekeyCommand}, command) {
			out = append(out, command)
		}
	}
	return strings.Join(out, " ")
}

func TestEveryCommandWithConfirmOfTheProgramForMacOSAsksAtATerminal(t *testing.T) {
	quicken(t)
	root, _, _, err := newMacProgram(io.Discard, "test", func(*os.File, *os.File) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	cases := confirmCases(t)
	// internal/userinstall tests the commands that both programs take from it.
	paths := slices.DeleteFunc(asktest.Paths(root), func(path string) bool { return path == "update" || path == "uninstall" })
	if known := slices.Sorted(maps.Keys(cases)); !slices.Equal(paths, known) {
		t.Fatalf("give every command with --confirm a command line in confirmCases\ncommands %q\nknown    %q", paths, known)
	}
	for path, c := range cases {
		t.Run(path, func(t *testing.T) {
			b := confirmFake()
			var run Backend = b
			if c.want == control.ControlProfileProposeCommand {
				run = waysFake{b, control.ProfileWayProposal, control.ProfileHost{Name: coupledName, Way: control.ProfileWayProposal, State: control.ProfileHostSubmitted}}
			}
			asktest.Check(t, func() (int, string) {
				code, _, stderr := runControl(t, run, stdinOf(c.stdin), strings.Fields(c.args)...)
				return code, stderr
			}, func() string { return didOf(b) }, c.want)
		})
	}
}

// What the person said yes to must still hold when the order goes out.
func TestAnOrderIsNotSentWhenWhatWasShownChangedMeanwhile(t *testing.T) {
	quicken(t)
	key := func(b fakeBackend) {
		b.answers[control.ControlStationKeyCommand] = control.ControlStationKeyResult{KeyFingerprint: "SHA256:another"}
	}
	for name, c := range map[string]struct {
		args   string
		change func(b fakeBackend)
	}{
		"key":             {"restart-service nginx.service", key},
		"permission":      {"restart-service nginx.service", func(b fakeBackend) { b.answers[control.ControlPermissionsCommand] = control.StationPermissionsResult{} }},
		"key for a stack": {"restart-stack web", key},
		"stack permission": {"restart-stack web", func(b fakeBackend) {
			b.answers[control.ControlStackAllowedCommand] = control.StationStackAllowedResult{}
		}},
		"container": {"restart-container web web-db-1", func(b fakeBackend) {
			b.answers[control.ControlStackAllowedCommand] = control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{
				{Engine: control.EngineSystem, Stack: "web", Actions: control.GrantActions, Containers: []string{"web-app-1"}}}}
		}},
	} {
		b := confirmFake()
		asked := asktest.Answers(t, map[int]func(){0: func() { c.change(b) }}, true)
		code, stdout, stderr := runControl(t, b, terminalOf(), append(append([]string{"propose"}, strings.Fields(c.args)...), "--host", coupledName)...)
		if code != 2 || stdout != "" || len(*asked) != 1 || !strings.Contains(stderr, "nothing was sent") || didOf(b) != "" || sent(b, control.ControlProposeCommand) != 0 {
			t.Errorf("%s: code %d, stdout %q, stderr %q, asked %q, did %q", name, code, stdout, stderr, *asked, *b.asked)
		}
	}
}

func TestADeviceOrAProfileIsShownAgainWhenTheHostsChangedMeanwhile(t *testing.T) {
	request, list := asktest.DeviceTexts(t)
	for command, c := range map[string]struct {
		args, stdin string
		changed     any
		second      string
	}{
		control.ControlDeviceProposeCommand: {"device propose --role read --stdin", request, control.DeviceProposeResult{Name: "laptop", Hosts: []control.DeviceHost{
			{Name: coupledName, State: control.DeviceNotProposed}, {Name: "new.example.org", State: control.DeviceNotProposed}}}, "to 2 hosts"},
		control.ControlDeviceImportCommand: {"device import --stdin", list, control.DeviceImportResult{AreaOn: true, Hosts: []control.DeviceImportHost{
			{Name: coupledName, Outcome: control.DeviceHostKept}}}, "Add 0 new hosts"},
	} {
		for _, again := range []bool{false, true} {
			b := confirmFake()
			asked := asktest.Answers(t, map[int]func(){0: func() { b.answers[command] = c.changed }}, true, again)
			code, _, stderr := runControl(t, b, stdinOf(c.stdin), strings.Fields(c.args)...)
			want := map[bool]string{true: command}[again]
			if len(*asked) != 2 || !strings.Contains((*asked)[1], c.second) || !strings.Contains(stderr, "It is now:") || didOf(b) != want || (code == 0) != again {
				t.Errorf("%s: code %d, stderr %q, asked %q, did %q", command, code, stderr, *asked, didOf(b))
			}
		}
	}
	// The host permits the direct way meanwhile, which the person did not see.
	b := &waysFake{confirmFake(), control.ProfileWayProposal, control.ProfileHost{}}
	asked := asktest.Answers(t, map[int]func(){0: func() { b.way = control.ProfileWayDirect }}, true)
	code, _, stderr := runControl(t, b, stdinOf(webProfile), "propose", "profile", "role", "--file", "-", "--host", coupledName)
	if code != 2 || len(*asked) != 2 || !strings.Contains((*asked)[0], "0 hosts assign it directly, and 1 get") || !strings.Contains((*asked)[1], "1 hosts assign it directly, and 0 get") ||
		!strings.Contains(stderr, "assigned directly") || didOf(b.fakeBackend) != "" {
		t.Errorf("profile: code %d, stderr %q, asked %q", code, stderr, *asked)
	}
}

// A caller with a terminal that asks for itself, as the interface does, gets the answer of a run without a terminal.
func TestTheDeviceCommandsOnlyShowWithPlan(t *testing.T) {
	request, list := asktest.DeviceTexts(t)
	for args, stdin := range map[string]string{"device propose --role read --stdin": request, "device import --stdin": list} {
		t.Run(args, func(t *testing.T) {
			b := confirmFake()
			code, stdout, stderr := runControl(t, b, stdinOf(stdin), strings.Fields(args)...)
			asked := asktest.Answers(t, nil, true)
			planCode, planOut, planErr := runControl(t, b, stdinOf(stdin), append(strings.Fields(args), "--plan")...)
			if code != 2 || planCode != code || planOut != stdout || planErr != stderr || len(*asked) != 0 || didOf(b) != "" {
				t.Errorf("code %d and %d, %q and %q, %q and %q, asked %q", code, planCode, stdout, planOut, stderr, planErr, *asked)
			}
		})
	}
}
