package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const observeFragment = "An observation after an update is running until "

// updatedDemo starts the service, updates demo-stack so that its observation runs, and returns the update run.
func updatedDemo(t *testing.T) string {
	t.Helper()
	startUpdate(t, okDeployer{})
	code, out, stderr := run(t, "stack", "update", "demo-stack", "--output", "json")
	if code != 0 {
		t.Fatalf("update: %d %s", code, stderr)
	}
	id, _ := rowsOf(t, out)[0]["run"].(string)
	if _, out, _ := run(t, "status", "--output", "json"); !strings.Contains(out, "stack.demo-stack.observe") {
		t.Fatalf("no observation after the update: %s", out)
	}
	return id
}

func toolCall(t *testing.T, command string, args, res any) {
	t.Helper()
	if err := callFor(context.Background(), peerLimit, engineTarget{}.endpoint(), command, args, res); err != nil {
		t.Fatalf("%s: %v", command, err)
	}
}

// The kit asks a question only at a real terminal, so the tests read the text the commands pass to it.
func questionFor(action, stack string) string {
	c := &cobra.Command{}
	c.SetContext(context.Background())
	return withObserveNotice(c, "Proceed?", action, stack)
}

func TestQuestionsNameTheRunningObservation(t *testing.T) {
	updatedDemo(t)
	for action, want := range map[string]string{
		control.ObserveActionStop:          "turns off the monitoring",
		control.ObserveActionStart:         "does not end the observation",
		control.ObserveActionRestart:       "interrupts a data migration",
		control.ObserveActionRollback:      "ends the observation",
		control.ObserveActionBackupRestore: "restores the backup of the update",
	} {
		got := questionFor(action, "demo-stack")
		if !strings.HasPrefix(got, observeFragment) || !strings.Contains(got, want) || !strings.HasSuffix(got, "\nProceed?") {
			t.Errorf("%s: %q", action, got)
		}
		if got := questionFor(action, "plain-stack"); got != "Proceed?" {
			t.Errorf("%s without observation: %q", action, got)
		}
	}
}

func TestToolResultsCarryTheNoticeOnlyDuringObservation(t *testing.T) {
	id := updatedDemo(t)
	// In this order, because a stack stopped through qhost refuses the return below until it is started.
	for _, tc := range []struct{ name, command, action string }{
		{"restart", control.StackRestartCommand, "interrupts a data migration"},
		{"stop", control.StackStopCommand, "turns off the monitoring"},
		{"start", control.StackStartCommand, "does not end the observation"},
	} {
		var res control.StackActionResult
		toolCall(t, tc.command, control.StackActionArgs{Stack: "demo-stack"}, &res)
		if !strings.HasPrefix(res.Notice, observeFragment) || !strings.Contains(res.Notice, tc.action) {
			t.Fatalf("%s notice = %q", tc.name, res.Notice)
		}
	}
	var plain control.StackActionResult
	toolCall(t, control.StackRestartCommand, control.StackActionArgs{Stack: "plain-stack"}, &plain)
	if plain.Notice != "" {
		t.Fatalf("notice without observation = %q", plain.Notice)
	}
	var ret control.ReturnRunResult
	toolCall(t, control.ReturnRunCommand, control.ReturnArgs{Stack: "demo-stack", Run: id, Data: control.ReturnKeepData}, &ret)
	if !strings.Contains(ret.Notice, "ends the observation") {
		t.Fatalf("return notice = %q", ret.Notice)
	}
	toolCall(t, control.StackRestartCommand, control.StackActionArgs{Stack: "demo-stack"}, &plain)
	if plain.Notice != "" {
		t.Fatalf("notice after the return ended the observation = %q", plain.Notice)
	}
}

func TestDeployAndSettingsSetWarnOnStderrWithoutAsking(t *testing.T) {
	settingsOf := func(t *testing.T) string {
		_, out, _ := run(t, "stack", "settings", "demo-stack", "--output", "json")
		raw, err := json.Marshal(settingsOfOutput(t, out))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for name, observed := range map[string]bool{"during observation": true, "without observation": false} {
		t.Run("deploy "+name, func(t *testing.T) {
			updatedDemo(t)
			stack := "demo-stack"
			if !observed {
				stack = "plain-stack"
			}
			code, _, stderr := run(t, "stack", "deploy", stack)
			if code != 0 || strings.Contains(stderr, "--yes") || strings.Contains(stderr, observeFragment) != observed {
				t.Fatalf("deploy: %d %q", code, stderr)
			}
		})
		t.Run("settings set "+name, func(t *testing.T) {
			updatedDemo(t)
			stack := "demo-stack"
			if !observed {
				stack = "plain-stack"
			}
			code, _, stderr := runWithStdin(t, "version: 1\nupdate: {observe: 0}\n", "stack", "settings", "set", stack, "--file", "-")
			if code != 0 || strings.Contains(stderr, "--yes") || strings.Contains(stderr, observeFragment) != observed {
				t.Fatalf("settings set: %d %q", code, stderr)
			}
			// Settings equal to the present ones commit nothing, so nothing ends the observation.
			code, _, stderr = runWithStdin(t, settingsOf(t), "stack", "settings", "set", stack, "--file", "-")
			if code != 0 || strings.Contains(stderr, observeFragment) {
				t.Fatalf("unchanged settings set: %d %q", code, stderr)
			}
		})
	}
}
