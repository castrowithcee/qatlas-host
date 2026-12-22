package roothelper

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestARecipientOfTheBackupKeysGoesWithAPairingOnly(t *testing.T) {
	f, st, key := stationFixture(t)
	// The form only: the writer of the key file checks the recipient itself.
	to := "age1" + strings.Repeat("q", 58)
	request := func(task, escrow string) string {
		data, _ := json.Marshal(stationArgs{ID: "office", Key: key, Escrow: escrow})
		return `{"task":"` + task + `","args":` + string(data) + `}`
	}
	if resp, _ := f.serve(t, request(TaskStationPair, to)); resp.Error != "" || len(st.pairs) != 1 || !strings.HasSuffix(st.pairs[0], " "+to) {
		t.Fatalf("answer %+v, pairs %v", resp, st.pairs)
	}
	for name, req := range map[string]string{
		"a swap":     request(TaskStationRekey, to),
		"yes":        request(TaskStationPair, "yes"),
		"upper case": request(TaskStationPair, strings.ToUpper(to)),
		"more":       request(TaskStationPair, to+" x"),
		"line end":   request(TaskStationPair, to+"\n"),
	} {
		if resp, _ := f.serve(t, req); resp.Error != CodeInvalidRequest {
			t.Errorf("%s: %+v", name, resp)
		}
	}
	if len(st.pairs) != 1 || len(st.rekeys) != 0 {
		t.Fatalf("a refused request reached the key file: %v %v", st.pairs, st.rekeys)
	}
}

func TestAVoucherGoesWithAPairingOnly(t *testing.T) {
	f, st, key := stationFixture(t)
	voucher := strings.Repeat("A", 86) + "=="
	request := func(task, voucher string) string {
		data, _ := json.Marshal(stationArgs{ID: "office", Key: key, Role: "propose", Voucher: voucher})
		return `{"task":"` + task + `","args":` + string(data) + `}`
	}
	if resp, _ := f.serve(t, request(TaskStationPair, voucher)); resp.Error != "" || len(st.pairs) != 1 || !strings.HasSuffix(st.pairs[0], " "+voucher) {
		t.Fatalf("answer %+v, pairs %v", resp, st.pairs)
	}
	for name, req := range map[string]string{
		"a swap":   request(TaskStationRekey, voucher),
		"short":    request(TaskStationPair, voucher[1:]),
		"more":     request(TaskStationPair, voucher+" role=read"),
		"line end": request(TaskStationPair, voucher+"\n"),
	} {
		if resp, _ := f.serve(t, req); resp.Error != CodeInvalidRequest {
			t.Errorf("%s: %+v", name, resp)
		}
	}
	if len(st.pairs) != 1 || len(st.rekeys) != 0 {
		t.Fatalf("a refused request reached the key file: %v %v", st.pairs, st.rekeys)
	}
}
