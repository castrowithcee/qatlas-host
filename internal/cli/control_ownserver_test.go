package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/sshdinfo"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

func TestControlInviteForAnOwnServerNamesTheGroupsAndIsNeverTheDefault(t *testing.T) {
	f := newChangeFixture(t, 0)
	useInviteHost(t, true)
	host := "SHA256:" + strings.Repeat("H", 43)
	inviteHost.sshd = func(*cobra.Command) (sshdinfo.Info, error) {
		return sshdinfo.Info{Port: 2222, KeyType: "ssh-ed25519", Fingerprint: host}, nil
	}
	all := strings.Join(stationperms.Groups(), " ")
	for i, c := range []struct {
		args []string
		tail string
	}{
		{nil, "propose keep-backup-keys"},
		{[]string{"--own-server"}, "propose keep-backup-keys own-server " + host + " " + all},
		{[]string{"--own-server=" + stationperms.GroupServices, "--keep-backup-keys=false"}, "propose own-server " + host + " " + stationperms.GroupServices},
	} {
		args := append([]string{"control", "invite", "--id", "desk", "--role", "propose", "--output", "json"}, c.args...)
		if code, out, _ := run(t, args...); code != 2 || strings.Contains(out, pairtoken.Prefix) || len(f.w.calls) != i {
			t.Fatalf("%v without --confirm: code %d, stdout %q", c.args, code, out)
		}
		code, out, errOut := run(t, append(args, "--confirm")...)
		if code != 0 || len(f.w.calls) != i+1 {
			t.Fatalf("%v: code %d, stderr %q", c.args, code, errOut)
		}
		if got := strings.Join(strings.Fields(f.w.calls[i])[4:], " "); got != c.tail {
			t.Errorf("%v: arguments after the key %q, want %q", c.args, got, c.tail)
		}
		tok, err := pairtoken.Decode(decode(t, out)["token"].(string))
		if err != nil || tok.OwnServer != (c.args != nil) || strings.Contains(errOut, "an earlier one refuses it") != tok.OwnServer {
			t.Errorf("%v: own server %v, %v, stderr %q", c.args, tok.OwnServer, err, errOut)
		}
	}
	ran := len(f.w.calls)
	for _, args := range [][]string{{"--own-server"}, {"--own-server", "--role", "read"}, {"--own-server", "--role", "propose", "--agent"}} {
		if code, out, _ := run(t, append([]string{"control", "invite", "--confirm"}, args...)...); code == 0 || strings.Contains(out, pairtoken.Prefix) || len(f.w.calls) != ran {
			t.Errorf("%v: code %d, stdout %q", args, code, out)
		}
	}
}

func TestTheActionsAndStationkeysAgreeOnTheVoucherOfALine(t *testing.T) {
	voucher := strings.Repeat("A", 86) + "=="
	for _, v := range []string{"", voucher} {
		k := stationkeys.Key{ID: "desk", Type: "ssh-ed25519", Key: "AAAAexample", Comment: hostchange.StationComment("propose", "") + hostchange.VoucherComment(v)}
		if _, ok := k.Paired("propose"); !ok || k.Voucher("propose") != v {
			t.Errorf("voucher %q: read as %q, %v", v, k.Voucher("propose"), ok)
		}
	}
}
