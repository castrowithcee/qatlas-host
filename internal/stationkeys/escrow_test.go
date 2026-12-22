package stationkeys

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

func newRecipient(t *testing.T) string {
	t.Helper()
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k.Recipient()
}

func TestAnInvitationSaysWhetherTheStationKeepsTheBackupKeys(t *testing.T) {
	inv := Invitation{ID: "office", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: exampleKey, Role: "propose", KeepKeys: true}
	line := inv.Line()
	if !strings.HasSuffix(line, " role=propose escrow=yes") {
		t.Fatalf("line = %q", line)
	}
	if got, ok := ParseInvitation(line, "propose"); !ok || got != inv {
		t.Fatalf("ParseInvitation = %+v, %v", got, ok)
	}
	plain := strings.TrimSuffix(line, " escrow=yes")
	if got, ok := ParseInvitation(plain, "propose"); !ok || got.KeepKeys {
		t.Fatalf("without it: %+v, %v", got, ok)
	}
	for _, bad := range []string{plain + " escrow=no", plain + " escrow=", plain + " escrow=" + newRecipient(t), line + " x"} {
		if _, ok := ParseInvitation(bad, "propose"); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, ok := ParseInvitation(line, "read"); ok {
		t.Error("accepted for another role")
	}
}

func TestPairedReadsTheRecipientOnlyFromACommentOfItsRole(t *testing.T) {
	to, voucher := newRecipient(t), strings.Repeat("A", 86)+"=="
	for comment, want := range map[string]struct {
		recipient string
		ok        bool
	}{
		"role=read":                          {"", true},
		"role=read escrow=" + to:             {to, true},
		"role=propose escrow=" + to:          {"", false},
		"role=read escrow=yes":               {"", false},
		"role=read escrow=":                  {"", false},
		"role=read escrow=" + to + " x":      {"", false},
		"role=read  escrow=" + to:            {"", false},
		"role=read escrow=" + to[:len(to)-1]: {"", false},
		"laptop":                             {"", false},

		"role=read voucher=" + voucher:                       {"", true},
		"role=read escrow=" + to + " voucher=" + voucher:     {to, true},
		"role=read voucher=" + voucher + " escrow=" + to:     {"", false},
		"role=read voucher=":                                 {"", false},
		"role=read voucher=" + voucher[1:]:                   {"", false},
		"role=read voucher=" + voucher + " x":                {"", false},
		"role=propose voucher=" + voucher:                    {"", false},
		"role=read escrow=" + to + " voucher=" + voucher[1:]: {"", false},
		"": {"", false},
	} {
		k, parsed := Parse(Key{ID: "office", Type: "ssh-ed25519", Key: exampleKey, Comment: comment}.Line())
		if got, ok := k.Paired("read"); !parsed || got != want.recipient || ok != want.ok {
			t.Errorf("%q: %q, %v", comment, got, ok)
		}
		if got, want := k.Voucher("read"), want.ok && strings.HasSuffix(comment, voucher); (got == voucher) != want || (got == "") == want {
			t.Errorf("%q: voucher %q", comment, got)
		}
	}
}
