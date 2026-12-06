package hostservice

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func channelProposal(t *testing.T, content any) control.ProposalSubmitArgs {
	t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	return control.ProposalSubmitArgs{Kind: control.ProposalKindHostNotifyChannel, Content: raw}
}

func TestAdministratorProposesAChannelOfTheHostAndRootApprovesItAndAddsIt(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(4100) // an administrator without root
	e := startNotify(t, &peer, &fakeSender{})
	var info control.ProposalInfo
	if err := e.do(control.ProposalSubmitCommand, channelProposal(t,
		control.ProposalNotifyChannel{Name: "ops", Type: control.NotifySlack, Events: []string{"failed"}}), &info); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(info.ID, control.HostProposalIDPrefix) || info.Kind != control.ProposalKindHostNotifyChannel {
		t.Fatalf("info = %+v", info)
	}
	// Submitting adds nothing.
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 0 {
		t.Fatalf("list after the submit = %+v, %v", list, err)
	}
	wantCode(t, e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil), control.CodeNotRoot)

	peer.Store(0)
	if err := e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil); err != nil {
		t.Fatal(err)
	}
	// The approving person enters the secret part with the add, as qhost proposal approve does.
	add := control.NotifyAddArgs{Name: "ops", Type: control.NotifySlack, Events: []string{"failed"}, Secret: inventedURL("https")}
	if err := e.do(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.ProposalResultCommand, control.ProposalResultArgs{ID: info.ID, Fingerprint: info.Fingerprint, Applied: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 1 || list.Channels[0].Name != "ops" {
		t.Fatalf("list after the approval = %+v, %v", list, err)
	}
	noSecret(t, "the action log", string(mustRead(t, filepath.Join(LogDir(e.stateDir)))), add.Secret)
}

func mustRead(t *testing.T, dir string) []byte {
	t.Helper()
	var all []byte
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, b...)
	}
	return all
}

func TestProposalOfAHostChannelCarriesNoSecretAndNoKnownName(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(4100)
	e := startNotify(t, &peer, &fakeSender{})
	secret := inventedURL("https")
	for name, content := range map[string]any{
		"secret named":  map[string]any{"name": "ops", "type": "slack", "secret": secret},
		"key named":     map[string]any{"name": "ops", "type": "webhook", "key": "demo"},
		"unknown field": map[string]any{"name": "ops", "type": "slack", "send_logs": true},
		"bad type":      map[string]any{"name": "ops", "type": "carrier-pigeon"},
		"bad name":      map[string]any{"name": "Ops Channel", "type": "slack"},
	} {
		t.Run(name, func(t *testing.T) {
			err := e.do(control.ProposalSubmitCommand, channelProposal(t, content), nil)
			wantCode(t, err, control.CodeInvalid)
			noSecret(t, "the refusal", err.Error(), secret)
		})
	}
	peer.Store(0)
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	peer.Store(4100)
	wantCode(t, e.do(control.ProposalSubmitCommand, channelProposal(t, control.ProposalNotifyChannel{Name: "ops", Type: control.NotifySlack}), nil), control.CodeInvalid)
}

func TestStateCheckNamesTheChannelFileOfANewerFormat(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(4100)
	e := startNotify(t, &peer, &fakeSender{})
	var res control.StateCheckResult
	if err := e.do(control.StateCheckCommand, nil, &res); err != nil || len(res.Refusals) != 0 {
		t.Fatalf("a fresh state = %+v, %v", res, err)
	}
	file := filepath.Join(e.stateDir, notifier.HostSettingsFile)
	if err := os.WriteFile(file, []byte(`{"schema":99,"channels":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.StateCheckCommand, nil, &res); err != nil || len(res.Refusals) != 1 ||
		res.Refusals[0].File != file || res.Refusals[0].Kind != control.StateRefusalFormat || res.Refusals[0].Found != 99 {
		t.Fatalf("a newer format = %+v, %v", res, err)
	}
}
