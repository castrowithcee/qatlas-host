package hostservice

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

func testRegistry(t *testing.T) (*control.Registry, map[string]string) {
	t.Helper()
	store := proposals.New(t.TempDir(), "", nil, nil, nil)
	reg, actions, err := (&server{}).registry(store)
	if err != nil {
		t.Fatal(err)
	}
	return reg, actions
}

// commandClasses is the class every command of the host service must have.
var commandClasses = map[string]control.Class{
	control.StatusCommand:                     control.ClassRead,
	control.HostLogListCommand:                control.ClassRead,
	control.HostLogVerifyCommand:              control.ClassRead,
	control.ProposalListCommand:               control.ClassRead,
	control.ProposalShowCommand:               control.ClassRead,
	control.ProposalSubmitCommand:             control.ClassPropose,
	control.ProposalWithdrawCommand:           control.ClassPropose,
	control.HostRecordCommand:                 control.ClassChange,
	control.HostLocalCommand:                  control.ClassChange,
	control.HostCommandsSetCommand:            control.ClassChange,
	control.HostCommandsStatusCommand:         control.ClassRead,
	control.HostUsageCommand:                  control.ClassRead,
	control.HostUsageHistoryCommand:           control.ClassRead,
	control.HostUsageHistorySetCommand:        control.ClassChange,
	control.HostUsageHistorySettingsCommand:   control.ClassRead,
	control.HostUsageStreamCommand:            control.ClassRead,
	control.HostResourceAlertsSetCommand:      control.ClassChange,
	control.HostResourceAlertsSettingsCommand: control.ClassRead,
	control.HostResourceAlertsCommand:         control.ClassRead,
	control.StationListCommand:                control.ClassRead,
	control.HostsCommand:                      control.ClassRead,
	control.ControlRedeemCommand:              control.ClassChange,
	control.ControlRekeyCommand:               control.ClassChange,
	control.ControlBackupKeysCommand:          control.ClassChange,
	control.ControlDeviceRequestCommand:       control.ClassChange,
	control.ControlDeviceProposeCommand:       control.ClassChange,
	control.ControlDeviceImportCommand:        control.ClassChange,
	control.ControlGroupSetCommand:            control.ClassChange,
	control.ControlGroupRenameCommand:         control.ClassChange,
	control.ControlRouteSetCommand:            control.ClassChange,
	control.ControlRouteClearCommand:          control.ClassChange,
	control.ControlProposeCommand:             control.ClassPropose,
	control.ControlProfileProposeCommand:      control.ClassPropose,
	control.ControlProfileAssignCommand:       control.ClassChange,
	control.ControlPermissionsCommand:         control.ClassRead,
	control.ControlStationKeyCommand:          control.ClassRead,
	control.ControlOrderCommand:               control.ClassChange,
	control.ControlStackOrderCommand:          control.ClassChange,
	control.ControlStackAllowedCommand:        control.ClassRead,
	control.ControlStackOrderStatusCommand:    control.ClassRead,
	control.ControlStackOrdersCommand:         control.ClassRead,
	control.ControlOrderStatusCommand:         control.ClassRead,
	control.ControlOrdersCommand:              control.ClassRead,
	control.ControlWithdrawCommand:            control.ClassPropose,
	control.ControlProposalsCommand:           control.ClassRead,
	control.ControlHandoverStartCommand:       control.ClassPropose,
	control.ControlHandoverContinueCommand:    control.ClassPropose,
	control.ControlHandoverShowCommand:        control.ClassRead,
	control.ControlMovePreviewCommand:         control.ClassRead,
	control.ControlMoveStartCommand:           control.ClassPropose,
	control.ControlMoveListCommand:            control.ClassRead,
	control.ControlMoveShowCommand:            control.ClassRead,
	control.ControlMoveContinueCommand:        control.ClassPropose,
	control.ControlMoveCancelCommand:          control.ClassPropose,
	control.ControlHandoverCancelCommand:      control.ClassPropose,
	control.StorageCommand:                    control.ClassRead,
	control.StorageCleanupCommand:             control.ClassChange,
	control.HostAuthEventsCommand:             control.ClassRead,
	control.HostAlertsCommand:                 control.ClassRead,
	control.HostSecurityCommand:               control.ClassRead,
	control.HostSecurityKnownCommand:          control.ClassChange,
	control.HostSecurityClearCommand:          control.ClassChange,
	control.HostSecurityAcceptCommand:         control.ClassChange,
	control.ProfileCompareCommand:             control.ClassRead,
	control.HostBackupCommand:                 control.ClassRead,
	control.HostUpdatesCommand:                control.ClassRead,
	control.HostSSHKeysCommand:                control.ClassRead,
	control.HostSoftwareBansCommand:           control.ClassRead,
	control.ProposalApproveCommand:            control.ClassChange,
	control.ProposalRejectCommand:             control.ClassChange,
	control.ProposalResultCommand:             control.ClassChange,
	control.StateCheckCommand:                 control.ClassRead,
	control.NotifyListCommand:                 control.ClassRead,
	control.NotifyAddCommand:                  control.ClassChange,
	control.NotifySetCommand:                  control.ClassChange,
	control.NotifyRemoveCommand:               control.ClassChange,
	control.NotifyTestCommand:                 control.ClassChange,
	control.NotifyFollowAllowedCommand:        control.ClassRead,
	control.NotifyFollowAllowCommand:          control.ClassChange,
	control.VaultStatusCommand:                control.ClassRead,
	control.VaultSetupCommand:                 control.ClassChange,
	control.VaultUnlockCommand:                control.ClassChange,
	control.VaultModeCommand:                  control.ClassChange,
	control.VaultPassphraseCommand:            control.ClassChange,
	control.VaultRecoveryCommand:              control.ClassChange,
	control.SoftwareSecretsSetCommand:         control.ClassChange,
	control.SoftwareSecretsDeleteCommand:      control.ClassChange,
	control.ProfileSourceCommand:              control.ClassRead,
	control.ProfileSourceFileCommand:          control.ClassRead,
	control.ProfileSourceProbeCommand:         control.ClassChange,
	control.ProfileSourceSetCommand:           control.ClassChange,
	control.ProfileSourceRemoveCommand:        control.ClassChange,
	control.ProfileSourceFetchCommand:         control.ClassChange,
}

func TestEveryCommandIsClassifiedWithTheHostScope(t *testing.T) {
	reg, actions := testRegistry(t)
	want := commandClasses
	entries := reg.Entries()
	if len(entries) != len(want) {
		t.Fatalf("%d commands registered, %d classified", len(entries), len(want))
	}
	for _, e := range entries {
		class, ok := want[e.Name]
		if !ok {
			t.Errorf("command %s is not classified", e.Name)
			continue
		}
		if e.Class != class || e.Scope != control.ScopeHost {
			t.Errorf("%s: class %s scope %s, want %s and host", e.Name, e.Class, e.Scope, class)
		}
		if actions[e.Name] == "" {
			t.Errorf("%s has no log action", e.Name)
		}
	}
}

// refusal reports the code of an access refusal, or "" when the request got past the access decision.
func refusal(err error) string {
	var ce *control.Error
	if errors.As(err, &ce) {
		switch ce.Code {
		case control.CodeNotRoot, control.CodeNotAdmin, control.CodeNoAccess:
			return ce.Code
		}
	}
	return ""
}

func TestAccessFollowsTheClassOfEachCommand(t *testing.T) {
	reg, _ := testRegistry(t)
	users := []struct {
		name       string
		uid        uint32
		refuseFrom func(control.Class) string
	}{
		{"root", 0, func(control.Class) string { return "" }},
		{"administrator", 4100, func(c control.Class) string {
			if c == control.ClassChange {
				return control.CodeNotRoot
			}
			return ""
		}},
		{"user without the administrator right", 4102, func(control.Class) string { return control.CodeNotAdmin }},
	}
	names := reg.Names()
	for _, u := range users {
		e := start(t, u.uid)
		for _, name := range names {
			cmd, _ := reg.Lookup(name)
			var out json.RawMessage
			err := e.do(name, json.RawMessage(`{}`), &out)
			if got, want := refusal(err), u.refuseFrom(cmd.Class); got != want {
				t.Errorf("%s runs %s (%s): refusal %q, want %q (err %v)", u.name, name, cmd.Class, got, want, err)
			}
		}
	}
	if !slices.IsSorted(names) {
		t.Fatal("names are not sorted")
	}
}
