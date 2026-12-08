package roothelper

import (
	"context"
	"strings"
	"testing"
	"time"
)

const f2bStatus = "Status\n|- Number of jail:\t3\n`- Jail list:\tsshd, recidive, -bad, bad name\n"

// fail2banFixture answers "status" with status and "get <jail> banip --with-time" with bans[jail]; a jail
// without an entry fails, as one that vanished does.
func fail2banFixture(t *testing.T, status string, bans map[string]string) (*fixture, *[][]string) {
	f := newFixture(t)
	var calls [][]string
	f.helper.Fail2ban = func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, args)
		if len(args) == 1 && args[0] == "status" {
			return status, nil
		}
		out, ok := bans[args[1]]
		if !ok {
			return "", errFail2banDown
		}
		return out, nil
	}
	return f, &calls
}

func serveBans(t *testing.T, f *fixture) (Fail2banBans, string) {
	t.Helper()
	resp, raw := f.serve(t, `{"task":"fail2ban-bans"}`)
	var got Fail2banBans
	if resp.Error != "" || decodeStrict(resp.Result, &got) != nil {
		t.Fatalf("answer = %s", raw)
	}
	return got, raw
}

func TestFail2banBansHoldTheFieldsOnly(t *testing.T) {
	f, calls := fail2banFixture(t, f2bStatus, map[string]string{
		"sshd": "192.0.2.7 \t2026-03-01 11:50:00 + 600 = 2026-03-01 12:00:00\n" +
			"2001:db8::1 \t2026-03-01 11:00:00 + -1 = 9999-12-31 23:59:59\n" +
			"not-an-address \t2026-03-01 11:50:00 + 600 = 2026-03-01 12:00:00\n" +
			"198.51.100.1 \t2026-03-01 11:50:00 + 600\n" +
			"198.51.100.2 \tyesterday 11:50:00 + 600 = 2026-03-01 12:00:00\n" +
			"\x1b[31m\n",
		"recidive": "",
	})
	got, raw := serveBans(t, f)
	if got.State != Fail2banOK || len(got.Bans) != 2 || got.Skipped != 2+4 || got.Truncated {
		t.Fatalf("result = %+v", got)
	}
	if b := got.Bans[0]; b.Jail != "sshd" || b.Address != "192.0.2.7" || b.Until == nil {
		t.Errorf("ban 0 = %+v", b)
	}
	if b := got.Bans[1]; b.Address != "2001:db8::1" || b.Until != nil {
		t.Errorf("ban 1 = %+v", b)
	}
	// Only jails with a plain name are asked for.
	if len(*calls) != 3 || strings.Join((*calls)[1], " ") != "get sshd banip --with-time" {
		t.Errorf("calls = %v", *calls)
	}
	if strings.Contains(raw, "not-an-address") || strings.Contains(raw, "\\u001b") {
		t.Errorf("the answer carries foreign text: %s", raw)
	}
}

func TestFail2banBansRunWithoutCapabilities(t *testing.T) {
	f, _ := fail2banFixture(t, f2bStatus, nil)
	serveBans(t, f)
	if len(f.kept) != 1 || len(f.kept[0]) != 0 {
		t.Errorf("capabilities = %v, want none", f.kept)
	}
}

func TestFail2banTimesAreLocalTimesOfTheHost(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("demo", 3600)
	t.Cleanup(func() { time.Local = local })
	f, _ := fail2banFixture(t, f2bStatus, map[string]string{
		"sshd": "192.0.2.7 \t2026-03-01 11:50:00 + 600 = 2026-03-01 12:00:00\n"})
	got, _ := serveBans(t, f)
	end := time.Date(2026, 3, 1, 11, 0, 0, 0, time.UTC)
	if b := got.Bans[0]; !b.Since.Equal(end.Add(-10*time.Minute)) || !b.Until.Equal(end) {
		t.Errorf("ban = %+v", b)
	}
}

func TestFail2banBansStates(t *testing.T) {
	for name, tc := range map[string]struct {
		err   error
		state string
	}{
		"not installed": {errFail2banMissing, Fail2banNotInstalled},
		"not running":   {errFail2banDown, Fail2banNotRunning},
	} {
		f := newFixture(t)
		f.helper.Fail2ban = func(context.Context, ...string) (string, error) { return "", tc.err }
		resp, raw := f.serve(t, `{"task":"fail2ban-bans"}`)
		var got Fail2banBans
		if err := decodeStrict(resp.Result, &got); err != nil || got.State != tc.state || got.Bans == nil || len(got.Bans) != 0 {
			t.Errorf("%s: %s, %v", name, raw, err)
		}
	}
}

func TestFail2banBansInputAndBound(t *testing.T) {
	f, _ := fail2banFixture(t, f2bStatus, nil)
	if resp, _ := f.serve(t, `{"task":"fail2ban-bans","args":{"jail":"sshd"}}`); resp.Error != CodeInvalidRequest {
		t.Errorf("error = %q", resp.Error)
	}
	line := "192.0.2.7 \t2026-03-01 11:50:00 + 600 = 2026-03-01 12:00:00\n"
	f, _ = fail2banFixture(t, f2bStatus, map[string]string{"sshd": strings.Repeat(line, maxBans+1)})
	resp, _ := f.serve(t, `{"task":"fail2ban-bans"}`)
	var got Fail2banBans
	if err := decodeStrict(resp.Result, &got); err != nil || len(got.Bans) != maxBans || !got.Truncated {
		t.Errorf("bound: %d bans, truncated %v, %v", len(got.Bans), got.Truncated, err)
	}
}
