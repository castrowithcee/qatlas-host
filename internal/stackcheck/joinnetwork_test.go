package stackcheck

import (
	"context"
	"strings"
	"testing"
)

func joinFindingsOf(t *testing.T, opts ...Option) []Finding {
	t.Helper()
	rep, err := Check(context.Background(), load(t, demoFiles()), fakeGit{}, false, opts...)
	if err != nil {
		t.Fatal(err)
	}
	var got []Finding
	for _, f := range rep[0].Findings {
		if strings.HasPrefix(f.Rule, "proxy-network-") {
			got = append(got, f)
		}
	}
	return got
}

func TestJoinWarningsSayWhatIsWrongWhyAndWhatHelps(t *testing.T) {
	const net = "qhost-proxy-demo-stack"
	for name, tc := range map[string]struct {
		join NetworkJoin
		rule string
		want []string
	}{
		"container not in the network": {NetworkJoin{Network: net, File: "/state/demo.yml", NotConnected: []string{"demo-app-1"}},
			RuleJoinNotConnected, []string{"demo-app-1", net, "docker compose up", "/state/demo.yml", "qhost stack deploy demo-stack"}},
		"network missing": {NetworkJoin{Network: net, NetworkMissing: true},
			RuleJoinNetworkGone, []string{net, "does not exist", "the compose files of the stack", "qhost stack deploy demo-stack"}},
		"problem": {NetworkJoin{Network: net, File: "/state/demo.yml", Problem: "service app is gone"},
			RuleJoinProblem, []string{"service app is gone", "qhost stack network join demo-stack"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := joinFindingsOf(t, JoinNetworks(map[string]NetworkJoin{"demo-stack": tc.join}))
			if len(got) != 1 || got[0].Rule != tc.rule || got[0].Severity != SeverityWarning {
				t.Fatalf("findings = %+v", got)
			}
			text := got[0].Cause + " " + got[0].Fix
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("%q lacks %q", text, w)
				}
			}
		})
	}
}

func TestNoJoinFactsGiveNoFinding(t *testing.T) {
	if got := joinFindingsOf(t); len(got) != 0 {
		t.Fatalf("findings = %+v", got)
	}
	if got := joinFindingsOf(t, JoinNetworks(map[string]NetworkJoin{"other": {NotConnected: []string{"x"}}})); len(got) != 0 {
		t.Fatalf("findings = %+v", got)
	}
}
