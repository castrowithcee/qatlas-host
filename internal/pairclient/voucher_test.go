package pairclient

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
)

func TestATokenForAnOwnServerVouchesForTheKeyOfTheStation(t *testing.T) {
	f := newFixture(t, func(line string) []byte {
		if strings.Contains(line, `"escrow"`) {
			return []byte(badRequestLine)
		}
		return []byte(okAnswer)
	})
	f.tok.OwnServer, f.recipient = true, "age1example"
	// The fake host knows the account of the role read only, which decides nothing here.
	f.tok.Role = pairtoken.RoleRead
	if _, err := f.redeem(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	single, err := ssh.ParsePrivateKey([]byte(f.tok.Key))
	if err != nil {
		t.Fatal(err)
	}
	own := base64.StdEncoding.EncodeToString(f.own.Marshal())
	// The attempt without the recipient keeps the voucher.
	for range 2 {
		var req controlserve.PairRequest
		if err := json.Unmarshal([]byte(<-f.host.Lines), &req); err != nil {
			t.Fatal(err)
		}
		if !stationorder.Vouched(base64.StdEncoding.EncodeToString(single.PublicKey().Marshal()), f.host.Fingerprint, "office", own, req.Voucher) {
			t.Errorf("the voucher %q does not hold", req.Voucher)
		}
	}
}

func TestAnyOtherTokenSendsNoVoucher(t *testing.T) {
	f := newFixture(t, answers(okAnswer))
	f.recipient = "age1example"
	if _, err := f.redeem(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	if line := <-f.host.Lines; strings.Contains(line, "voucher") {
		t.Fatalf("line = %q", line)
	}
}
