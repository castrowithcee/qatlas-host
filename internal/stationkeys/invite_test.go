package stationkeys

import (
	"testing"
	"time"
)

func TestInvitationLineIsNeverAStation(t *testing.T) {
	inv := Invitation{ID: "office", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: "AAAAC3NzaC1lZDI1NTE5AAAAIDemo"}
	line := inv.Line()
	if _, ok := Parse(line); ok {
		t.Fatalf("Parse reads the invitation %q as a station", line)
	}
	got, ok := ParseInvitation(line)
	if !ok || got != inv {
		t.Fatalf("ParseInvitation = %+v, %v", got, ok)
	}
	if _, ok := ParseInvitation(Key{ID: "office", Type: "ssh-ed25519", Key: inv.Key}.Line()); ok {
		t.Fatal("a station line is read as an invitation")
	}
	for _, bad := range []string{"", line + " extra", line[:len(line)-len(" role=read")], "x" + line} {
		if _, ok := ParseInvitation(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}
