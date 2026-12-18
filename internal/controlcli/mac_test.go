package controlcli

import (
	"strings"
	"testing"
)

func TestTheProgramForMacOSAnswersVersionAndHelpAndRefusesWhatLeadsAHost(t *testing.T) {
	run := func(args ...string) (int, string, string) {
		var out, errOut strings.Builder
		return Run(args, &out, &errOut, "1.2.3"), out.String(), errOut.String()
	}
	if code, out, _ := run("version"); code != 0 || !strings.Contains(out, "1.2.3") {
		t.Fatalf("version: code %d, %q", code, out)
	}
	code, out, _ := run("control", "--help")
	for _, want := range []string{"redeem", "hosts", "passphrase", "rekey", "route", "propose"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("control --help lacks %q: code %d, %q", want, code, out)
		}
	}
	for _, args := range [][]string{{"stack", "list"}, {"host", "users"}, {"control", "invite", "--role", "read"}, {"control", "list"}, {"control", "remove", "office"}} {
		if code, _, stderr := run(args...); code == 0 || !strings.Contains(stderr, "not available on macOS") {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
}
