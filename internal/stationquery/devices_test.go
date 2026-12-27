package stationquery

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
)

// deviceJSON is a proposal of a device as a host answers it.
func deviceJSON(name, fingerprint, role, more string) string {
	p := proposalJSON("open", "control.admit", `["`+name+`","`+role+`"]`)
	return strings.TrimSuffix(p, "}") + `,"device":{"name":"` + name + `","fingerprint":"` + fingerprint + `","role":"` + role + `"` + more + `}}`
}

func newDevice(t *testing.T) (control.StationDeviceArgs, string) {
	t.Helper()
	key, _ := pairclienttest.NewKey(t)
	return control.StationDeviceArgs{Name: "laptop", Key: base64.StdEncoding.EncodeToString(key.PublicKey().Marshal()), Role: "read"},
		ssh.FingerprintSHA256(key.PublicKey())
}

func TestProposeDeviceSendsTheDeviceOnceAndTakesOnlyItsOwnAnswer(t *testing.T) {
	args, fp := newDevice(t)
	_, otherFP := newDevice(t)
	for name, c := range map[string]struct {
		answer string
		ok     bool
	}{
		"the device":             {deviceJSON("laptop", fp, "read", ""), true},
		"another key":            {deviceJSON("laptop", otherFP, "read", ""), false},
		"another name":           {deviceJSON("desk", fp, "read", ""), false},
		"another role":           {deviceJSON("laptop", fp, "propose", ""), false},
		"backup keys not wanted": {deviceJSON("laptop", fp, "read", `,"keeps_backup_keys":true`), false},
		"no device":              {proposalJSON("open", "control.admit", `[]`), false},
	} {
		keys := newKeys(t)
		host, p := proposeFixture(t, []byte(okAnswer(c.answer)), keys.Current)
		got, err := ProposeDevice(context.Background(), p, keys, args)
		if c.ok && (err != nil || got.ID != testID || got.Device.Fingerprint != fp) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		if !c.ok {
			wantReason(t, err, ReasonUnclear)
		}
		if line := <-host.Lines; line != `{"v":1,"question":"station.propose-device","args":{"name":"laptop","key":"`+args.Key+`","role":"read"}}` || lines(host) != 0 {
			t.Errorf("%s: sent %q and %d more", name, line, lines(host))
		}
	}
}

func TestAnOlderHostTakesNoDeviceAndTheListSaysSoBefore(t *testing.T) {
	args, fp := newDevice(t)
	for _, code := range []string{control.CodeNotAllowed, control.CodeBadRequest} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(refusal(code, "x")), keys.Current)
		_, err := ProposeDevice(context.Background(), p, keys, args)
		wantReason(t, err, ReasonUnsupported)
	}
	for answer, want := range map[string]bool{
		`{"proposals":[]}`: false,
		`{"proposals":[` + deviceJSON("laptop", fp, "read", "") + `],"devices":true}`:         true,
		`{"proposals":[` + deviceJSON(`lap\u001b[31m`, fp, "admin", "") + `],"devices":true}`: true,
	} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(okAnswer(answer)), keys.Current)
		got, err := Proposals(context.Background(), p, keys)
		if err != nil || got.Devices != want {
			t.Fatalf("%s: %+v, %v", answer, got, err)
		}
		for _, one := range got.Proposals {
			if valid := !strings.Contains(answer, "admin"); (one.Device != nil) != valid || strings.Contains(strings.Join(one.Args, ""), "\x1b") {
				t.Errorf("%s: %+v", answer, one)
			}
		}
	}
}
