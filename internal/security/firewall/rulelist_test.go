package firewall

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

func TestTheRuleListHoldsNumbersAndFixedWordsOnly(t *testing.T) {
	out := map[string]string{
		"systemctl is-active nftables": "active",
		"nft list ruleset": "table inet demo-table {\n\tchain input {\n\t\ttype filter hook input priority 0; policy drop;\n\t\tct state established accept\n" +
			"\t\ttcp dport { 80, 443 } accept comment \"demo words\"\n\t\tip saddr 192.0.2.7 udp dport 5000-5010 accept\n\t\tjump demo-chain\n\t}\n}\n",
	}
	env := Env{FS: fstest.MapFS{}, IsRoot: func() bool { return true }, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		return []byte(out[strings.Join(append([]string{name}, args...), " ")]), nil
	}}
	list, state := ReadRuleList(context.Background(), env)
	got, _ := json.Marshal(list.IPv4)
	want := `{"default":"block","rules":[{"action":"allow","protocol":"tcp","ports":["80","443"]},{"action":"allow","protocol":"udp","ports":["5000-5010"],"limited":true},{"action":"block","unclear":true}]}`
	if state != RulesRead || string(got) != want {
		t.Errorf("%s: %s", state, got)
	}
	env.IsRoot = func() bool { return false }
	if list, state := ReadRuleList(context.Background(), env); state != RulesNeedRoot || list.IPv4 != nil {
		t.Errorf("without root: %s %+v", state, list)
	}
	odd := (&ruleset{rules: []rule{{proto: "demo words", accept: true}}}).list()
	if odd.Rules[0].Protocol != "" || !odd.Rules[0].Unclear {
		t.Errorf("a protocol that is no word was kept: %+v", odd.Rules[0])
	}
}
