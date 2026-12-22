package controlcli

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestTheProgramForMacOSAnswersVersionAndHelpAndRefusesWhatLeadsAHost(t *testing.T) {
	run := func(args ...string) (int, string, string) {
		var out, errOut strings.Builder
		return Run(args, &out, &errOut, "1.2.3", nil), out.String(), errOut.String()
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

func TestTheInterfaceOpensAtATerminalForThePersonOnly(t *testing.T) {
	file, err := os.Create(t.TempDir() + "/terminal")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	env := Env{Terminal: Terminal{Stdin: func() io.Reader { return file }, IsTerminal: func(f *os.File) bool { return f == file }}}
	opened := 0
	open := func(in, out *os.File) error { opened++; return errors.New("an invented cause") }
	run := func(euid int, agent bool, stdout io.Writer) error {
		env.Facts.Euid, env.agent = func() int { return euid }, func() bool { return agent }
		return env.newTUICommand(stdout, open).RunE(nil, nil)
	}
	for want, err := range map[string]error{"as root": run(0, false, file), "not for an agent": run(1000, true, file), "needs a terminal": run(1000, false, &strings.Builder{})} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want a refusal %q", err, want)
		}
	}
	if opened != 0 {
		t.Fatal("a refusal opened the interface")
	}
	if err := run(1000, false, file); opened != 1 || err == nil || !strings.Contains(err.Error(), "an invented cause") {
		t.Fatalf("opened %d times, %v", opened, err)
	}
}
