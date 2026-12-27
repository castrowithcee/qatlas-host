package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/clitext/asktest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// served is a call whose effect is one call of command at the service fake.
func served(fake *fakeService, command string, args ...string) confirmCall {
	return confirmCall{args: args, want: command, did: func() string {
		return strings.TrimSpace(strings.Repeat(command+" ", fake.count(command)))
	}}
}

// confirmedOnly answers for a command that only looks unless its arguments have confirm set, and keeps what it did in did.
func confirmedOnly(command string, did *[]string, answer func(confirm bool) any) fakeHandlers {
	return fakeHandlers{command: func(raw json.RawMessage) any {
		var a struct{ Confirm bool }
		_ = json.Unmarshal(raw, &a)
		if a.Confirm {
			*did = append(*did, command)
		}
		return answer(a.Confirm)
	}}
}

// orderedCall is a change that a coupled host permits this station, as the answer permits to the command allowed says.
func orderedCall(allowed string, permits any, order string, args ...string) func(*testing.T) confirmCall {
	return func(t *testing.T) confirmCall {
		done := control.StationOrderResult{State: control.StationOrderDone}
		fake := startFakeHostService(t, fakeHandlers{
			control.ControlStationKeyCommand: func(json.RawMessage) any { return control.ControlStationKeyResult{KeyFingerprint: demoStationKey} },
			allowed:                          func(json.RawMessage) any { return permits },
			order:                            func(json.RawMessage) any { return done },
		})
		return served(fake, order, append(append([]string{"control", "propose"}, args...), "--host", "web.example.org")...)
	}
}

func hostOrder(action string, args ...string) func(*testing.T) confirmCall {
	return orderedCall(control.ControlPermissionsCommand, control.StationPermissionsResult{Groups: []control.StationPermission{{Group: "demo", Actions: []string{action}}}},
		control.ControlOrderCommand, args...)
}

func stackOrder(args ...string) func(*testing.T) confirmCall {
	return orderedCall(control.ControlStackAllowedCommand, control.StationStackAllowedResult{Stacks: []control.StationStackAllowed{
		{Engine: control.EngineSystem, Stack: "shop", Actions: control.GrantActions, Containers: []string{"shop-web-1"}}}},
		control.ControlStackOrderCommand, append(args, "--engine", control.EngineSystem)...)
}

// setupCall is a setup whose commands are kept in ran and count as one effect.
func setupCall(ran *[]string, args ...string) confirmCall {
	return confirmCall{args: args, want: "steps", did: func() string {
		if len(*ran) > 0 {
			return "steps"
		}
		return ""
	}}
}

// confirmServiceCalls are confirmCalls for the commands that change something without an action of the host.
var confirmServiceCalls = map[string]func(*testing.T) confirmCall{
	"backup restore-host discard": func(t *testing.T) confirmCall {
		useGuided(t)
		file := filepath.Join(guidedDir, "progress.json")
		writeTestFile(t, file, "{")
		return confirmCall{args: []string{"backup", "restore-host", "discard"}, want: "discarded", did: func() string {
			if _, err := os.Lstat(file); err == nil {
				return ""
			}
			return "discarded"
		}}
	},
	"control rekey": func(t *testing.T) confirmCall {
		return served(startFakeHostService(t, rekeyHandlers(control.RekeyResult{})), control.ControlRekeyCommand, "control", "rekey")
	},
	"control device propose": func(t *testing.T) confirmCall {
		var did []string
		request, _ := asktest.DeviceTexts(t)
		startFakeHostService(t, confirmedOnly(control.ControlDeviceProposeCommand, &did, func(bool) any {
			return control.DeviceProposeResult{Name: "laptop", Hosts: []control.DeviceHost{{Name: "web.example.org", State: control.DeviceNotProposed}}}
		}))
		return confirmCall{args: []string{"control", "device", "propose", "--role", "read", "--stdin"}, stdin: request,
			want: control.ControlDeviceProposeCommand, did: func() string { return strings.Join(did, " ") }}
	},
	"control device import": func(t *testing.T) confirmCall {
		var did []string
		_, list := asktest.DeviceTexts(t)
		startFakeHostService(t, confirmedOnly(control.ControlDeviceImportCommand, &did, func(bool) any {
			return control.DeviceImportResult{AreaOn: true, Hosts: []control.DeviceImportHost{{Name: "web.example.org", Outcome: control.DeviceHostNew}}}
		}))
		return confirmCall{args: []string{"control", "device", "import", "--stdin"}, stdin: list,
			want: control.ControlDeviceImportCommand, did: func() string { return strings.Join(did, " ") }}
	},
	"control stacks-access": func(t *testing.T) confirmCall {
		fake := startFakeService(t, fakeHandlers{control.StationAccessSetCommand: func(json.RawMessage) any { return control.StationAccessInfo{On: true} }})
		return served(fake, control.StationAccessSetCommand, "control", "stacks-access", "on")
	},
	"control propose restart-service":   hostOrder(hostchange.ActionServiceRestart, "restart-service", "nginx.service"),
	"control propose updates":           hostOrder(hostchange.ActionPackagesUpgrade, "updates"),
	"control propose recipe":            hostOrder(hostchange.ActionRecipeInstall, "recipe", "tmux"),
	"control propose restart-stack":     stackOrder("restart-stack", "shop"),
	"control propose update-stack":      stackOrder("update-stack", "shop"),
	"control propose check-stack":       stackOrder("check-stack", "shop"),
	"control propose restart-container": stackOrder("restart-container", "shop", "shop-web-1"),
	"control propose profile": func(t *testing.T) confirmCall {
		var did []string
		startFakeHostService(t, confirmedOnly(control.ControlProfileProposeCommand, &did, func(confirm bool) any {
			h := control.ProfileHost{Name: "web.example.org", State: control.ProfileHostReady, Way: control.ProfileWayProposal}
			if confirm {
				h.State = control.ProfileHostSubmitted
			}
			return control.ProfileProposeResult{Hosts: []control.ProfileHost{h}}
		}))
		return confirmCall{args: []string{"control", "propose", "profile", "role", "--file", "-", "--host", "web.example.org"}, stdin: "format: 1\nupdates: {automatic: true}\n",
			want: control.ControlProfileProposeCommand, did: func() string { return strings.Join(did, " ") }}
	},
	"deploy-service setup": func(t *testing.T) confirmCall {
		_, ran := useHostRoot(t, 0)
		return setupCall(ran, "deploy-service", "setup")
	},
	"hook-service setup": func(t *testing.T) confirmCall {
		_, ran := useHookHostRoot(t, 0)
		return setupCall(ran, "hook-service", "setup")
	},
	"uninstall": func(t *testing.T) confirmCall {
		_, ran := useUninstallRoot(t, 0)
		return setupCall(ran, "uninstall")
	},
	"update": func(t *testing.T) confirmCall {
		signer := releasetest.NewSigner(t)
		h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
		return confirmCall{args: []string{"update"}, want: "restarted qhost", did: func() string {
			return strings.TrimSuffix("restarted "+strings.Join(h.restarted(), " "), "restarted ")
		}}
	},
	"grant add": func(t *testing.T) confirmCall {
		engineHost(t, useFolderHost(t))
		var did []string
		grant := control.Grant{ID: "g1", User: "demo-admin", Action: control.GrantActionUpdateRun, Stack: "shop"}
		handlers := confirmedOnly(control.GrantAddCommand, &did, func(confirm bool) any { return control.GrantAddResult{Grant: grant, Applied: confirm} })
		startFakeService(t, withStatus(handlers, nil, "shop"))
		return confirmCall{args: []string{"grant", "add", "demo-admin", control.GrantActionUpdateRun, "shop"}, want: control.GrantAddCommand,
			did: func() string { return strings.Join(did, " ") }}
	},
	"grant remove": func(t *testing.T) confirmCall {
		grant := control.Grant{ID: "g1", User: "demo-admin", Action: control.GrantActionUpdateRun, Stack: "shop"}
		fake := startFakeService(t, fakeHandlers{
			control.GrantListCommand:   func(json.RawMessage) any { return control.GrantListResult{Grants: []control.GrantInfo{{Grant: grant}}} },
			control.GrantRemoveCommand: func(json.RawMessage) any { return control.GrantRemoveResult{Grant: grant} },
		})
		return served(fake, control.GrantRemoveCommand, "grant", "remove", "g1")
	},
	"profile apply": func(t *testing.T) confirmCall {
		_, steps := useDrift(t, 0)
		*steps = []profile.Step{{Action: hostchange.ActionPackagesRefresh}}
		return confirmCall{args: []string{"profile", "apply"}, want: hostchange.ActionPackagesRefresh}
	},
	"profile source set": func(t *testing.T) confirmCall {
		fake := startFakeHostService(t, fakeHandlers{control.ProfileSourceSetCommand: func(json.RawMessage) any { return control.ProfileSourceResult{Set: true} }})
		return served(fake, control.ProfileSourceSetCommand, "profile", "source", "set", "/srv/profiles")
	},
	"profile source remove": func(t *testing.T) confirmCall {
		fake := startFakeHostService(t, fakeHandlers{control.ProfileSourceRemoveCommand: func(json.RawMessage) any { return control.ProfileSourceResult{} }})
		return served(fake, control.ProfileSourceRemoveCommand, "profile", "source", "remove")
	},
	"proposal run": func(t *testing.T) confirmCall {
		sh := &fakeShell{}
		startCommandRunEnv(t, 0, &commandRunEnv{enabled: true, commands: []string{"touch /srv/example/a"}}, sh)
		return confirmCall{args: []string{"proposal", "run", demoHostProposalID}, want: "touch /srv/example/a", did: sh.commands}
	},
	"proposal approve": func(t *testing.T) confirmCall {
		useFolderHost(t)
		env := &settingsEnv{content: settingsContent()}
		startSettingsEnv(t, env)
		useReviewedRun(t, "")
		return confirmCall{args: []string{"proposal", "approve", approveID, "--fingerprint", "fp-one"}, want: "approve", did: func() string {
			if strings.Contains(env.history(), "approve") {
				return "approve"
			}
			return ""
		}}
	},
	"stack promote": func(t *testing.T) confirmCall {
		system, _, _ := promoteHosts(t, []control.PromoteStepInfo{{Variable: "APP_VERSION", From: "1.2.0", To: "1.3.0"}}, control.PromoteRunResult{Run: "r1", Result: "succeeded"})
		return served(system, control.PromoteRunCommand, "stack", "promote", "stage", "prod")
	},
	"stack handover resolve": func(t *testing.T) confirmCall {
		h := control.HandoverInfo{ID: "m-1", Stack: "shop", Peer: "old-host", Side: control.HandoverTarget, State: control.HandoverNeedsAdmin}
		engineHost(t, useFolderHost(t))
		fake := startFakeService(t, fakeHandlers{
			control.HandoverListCommand: func(json.RawMessage) any { return control.HandoverListResult{Handovers: []control.HandoverInfo{h}} },
			control.StacksListCommand:   func(json.RawMessage) any { return control.StacksResult{Stacks: []control.StackInfo{{Name: "shop"}}} },
			control.HandoverDoneCommand: func(json.RawMessage) any { return h },
		})
		return served(fake, control.HandoverDoneCommand, "stack", "handover", "resolve", "m-1", "--outcome", handoverRuns)
	},
}
