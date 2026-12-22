package roothelper

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// fakeStations records what the tasks ask of the key file and answers with err and removed.
type fakeStations struct {
	pairs   []string
	rekeys  []string
	sweeps  []time.Time
	err     error
	removed []string
}

func (s *fakeStations) Pair(id, key, role, recipient, voucher string, now time.Time) error {
	s.pairs = append(s.pairs, strings.TrimSpace(role+" "+id+" "+key+" "+now.Format(time.RFC3339)+" "+recipient+" "+voucher))
	return s.err
}

func (s *fakeStations) Rekey(id, key, role string) error {
	s.rekeys = append(s.rekeys, role+" "+id+" "+key)
	return s.err
}

func (s *fakeStations) Sweep(now time.Time) ([]string, error) {
	s.sweeps = append(s.sweeps, now)
	return s.removed, s.err
}

func stationFixture(t *testing.T) (*fixture, *fakeStations, string) {
	t.Helper()
	f := newFixture(t)
	st := &fakeStations{}
	f.helper.Stations = st
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return f, st, base64.StdEncoding.EncodeToString(k.Marshal())
}

func pairRequest(id, key string) string { return stationRequest(TaskStationPair, id, key) }

func stationRequest(task, id, key string) string {
	data, _ := json.Marshal(Request{Task: task, Args: json.RawMessage(`{"id":"` + id + `","key":"` + key + `"}`)})
	return string(data)
}

func TestStationPairTakesAnIDAndAnEd25519KeyOnly(t *testing.T) {
	f, st, key := stationFixture(t)
	if resp, _ := f.serve(t, pairRequest("office", key)); resp.Error != "" || string(resp.Result) != "{}" {
		t.Fatalf("answer = %+v", resp)
	}
	if want := "read office " + key + " " + testNow.Format(time.RFC3339); len(st.pairs) != 1 || st.pairs[0] != want {
		t.Fatalf("pairs = %v", st.pairs)
	}
	for name, req := range map[string]string{
		"bad id":    pairRequest("Office", key),
		"long id":   pairRequest(strings.Repeat("a", 33), key),
		"short key": pairRequest("office", key[:20]),
		"with type": pairRequest("office", "ssh-ed25519 "+key),
		"rsa":       pairRequest("office", "AAAAB3NzaC1yc2EAAAADAQABAAABAQ"+strings.Repeat("A", 38)),
		"path":      `{"task":"station-pair","args":{"id":"office","key":"` + key + `","path":"/etc/shadow"}}`,
		"no args":   `{"task":"station-pair"}`,
	} {
		if resp, _ := f.serve(t, req); resp.Error != CodeInvalidRequest {
			t.Errorf("%s: answer %+v", name, resp)
		}
	}
	if len(st.pairs) != 1 {
		t.Fatalf("a refused request reached the key file: %v", st.pairs)
	}
	if strings.Contains(f.log.String(), key) {
		t.Fatalf("the log holds the key: %s", f.log.String())
	}
}

func TestStationPairPassesItsRefusalsOnAndFailsWithoutTheKeyFile(t *testing.T) {
	f, st, key := stationFixture(t)
	for err, code := range map[error]string{
		ErrNoInvitation: CodeNoInvitation, ErrKeyInUse: CodeKeyInUse, errors.New("disk full"): CodeFailed,
	} {
		st.err = err
		if resp, _ := f.serve(t, pairRequest("office", key)); resp.Error != code {
			t.Errorf("%v: answer %+v", err, resp)
		}
	}
	f.helper.Stations = nil
	if resp, _ := f.serve(t, pairRequest("office", key)); resp.Error != CodeFailed {
		t.Fatalf("without the key file: %+v", resp)
	}
	if resp, _ := f.serve(t, `{"task":"station-sweep"}`); resp.Error != CodeFailed {
		t.Fatalf("sweep without the key file: %+v", resp)
	}
}

func TestStationSweepReturnsValidIDsOnly(t *testing.T) {
	f, st, _ := stationFixture(t)
	st.removed = []string{"late", "Bad id\x1b", "edge"}
	resp, _ := f.serve(t, `{"task":"station-sweep"}`)
	var res StationSweep
	if resp.Error != "" || json.Unmarshal(resp.Result, &res) != nil || strings.Join(res.Removed, ",") != "late,edge" {
		t.Fatalf("answer = %+v", resp)
	}
	if len(st.sweeps) != 1 || !st.sweeps[0].Equal(testNow) {
		t.Fatalf("sweeps = %v", st.sweeps)
	}
	if resp, _ := f.serve(t, `{"task":"station-sweep","args":{"before":1}}`); resp.Error != CodeInvalidRequest {
		t.Fatalf("argument accepted: %+v", resp)
	}
	if len(f.kept) != 2 || f.kept[0] != nil || f.kept[1] != nil {
		t.Fatalf("capabilities kept = %v", f.kept)
	}
}

func TestStationRekeyTakesAnIDAndAnEd25519KeyOnly(t *testing.T) {
	f, st, key := stationFixture(t)
	if resp, _ := f.serve(t, stationRequest(TaskStationRekey, "office", key)); resp.Error != "" || string(resp.Result) != "{}" {
		t.Fatalf("answer = %+v", resp)
	}
	if len(st.rekeys) != 1 || st.rekeys[0] != "read office "+key {
		t.Fatalf("rekeys = %v", st.rekeys)
	}
	for name, req := range map[string]string{
		"bad id":    stationRequest(TaskStationRekey, "Office", key),
		"short key": stationRequest(TaskStationRekey, "office", key[:20]),
		"with type": stationRequest(TaskStationRekey, "office", "ssh-ed25519 "+key),
		"old key":   `{"task":"station-rekey","args":{"id":"office","key":"` + key + `","old":"` + key + `"}}`,
		"no args":   `{"task":"station-rekey"}`,
	} {
		if resp, _ := f.serve(t, req); resp.Error != CodeInvalidRequest {
			t.Errorf("%s: answer %+v", name, resp)
		}
	}
	if len(st.rekeys) != 1 || len(st.pairs) != 0 {
		t.Fatalf("a refused request reached the key file: %v %v", st.rekeys, st.pairs)
	}
	if strings.Contains(f.log.String(), key) {
		t.Fatalf("the log holds the key: %s", f.log.String())
	}
	for _, kept := range f.kept {
		if kept != nil {
			t.Fatalf("capabilities kept = %v", f.kept)
		}
	}
}

func TestStationRekeyPassesItsRefusalsOnAndFailsWithoutTheKeyFile(t *testing.T) {
	f, st, key := stationFixture(t)
	for err, code := range map[error]string{
		ErrNoStation: CodeNoStation, ErrKeyInUse: CodeKeyInUse, errors.New("disk full"): CodeFailed,
	} {
		st.err = err
		if resp, _ := f.serve(t, stationRequest(TaskStationRekey, "office", key)); resp.Error != code {
			t.Errorf("%v: answer %+v", err, resp)
		}
	}
	f.helper.Stations = nil
	if resp, _ := f.serve(t, stationRequest(TaskStationRekey, "office", key)); resp.Error != CodeFailed {
		t.Fatalf("without the key file: %+v", resp)
	}
}

func TestTheRoleOfAStationTaskIsProposeOrLeftOut(t *testing.T) {
	f, st, key := stationFixture(t)
	withRole := func(task, role string) string {
		return `{"task":"` + task + `","args":{"id":"desk","key":"` + key + `","role":"` + role + `"}}`
	}
	for _, task := range []string{TaskStationPair, TaskStationRekey} {
		if resp, _ := f.serve(t, withRole(task, "propose")); resp.Error != "" {
			t.Errorf("%s: %+v", task, resp)
		}
		for _, role := range []string{"read", "admin", "../x"} {
			if resp, _ := f.serve(t, withRole(task, role)); resp.Error != CodeInvalidRequest {
				t.Errorf("%s as %q: %+v", task, role, resp)
			}
		}
	}
	if len(st.pairs) != 1 || !strings.HasPrefix(st.pairs[0], "propose desk ") || len(st.rekeys) != 1 || st.rekeys[0] != "propose desk "+key {
		t.Fatalf("pairs %v, rekeys %v", st.pairs, st.rekeys)
	}
}

func TestTheClientLeavesTheRoleReadOut(t *testing.T) {
	for role, want := range map[string]string{"read": `{"id":"desk","key":"K"}`, "propose": `{"id":"desk","key":"K","role":"propose"}`} {
		if data, err := json.Marshal(newStationArgs("desk", "K", role)); err != nil || string(data) != want {
			t.Errorf("%s: %s, %v", role, data, err)
		}
	}
}
