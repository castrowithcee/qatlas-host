package hostchange

import (
	"errors"
	"os"
	"testing"
	"time"
)

// readLine is the line of the station id with the key blob as pairing writes it, with its newline.
func readLine(id, blob string) string { return stationLine(id, "ssh-ed25519 "+blob+" role=read") }

func TestRekeySwapsTheKeyOfTheOwnLineAndKeepsEveryOtherByte(t *testing.T) {
	old, other := newBlob(t), newBlob(t)
	inv, _ := inviteAt(t, "late", inviteNowFixed.Add(time.Hour))
	head := "# by hand\n" + readLine("alpha", other) + inv
	for name, tail := range map[string]string{"in the middle": readLine("beta", newBlob(t)) + "no newline at the end", "last": ""} {
		t.Run(name, func(t *testing.T) {
			line := readLine("office", old)
			if tail == "" {
				line = line[:len(line)-1]
			}
			_, path := stationFixture(t, head+line+tail)
			key := newBlob(t)
			if err := RekeyStation("office", key, "read"); err != nil {
				t.Fatal(err)
			}
			want := readLine("office", key)
			if tail == "" {
				want = want[:len(want)-1]
			}
			if got, _ := os.ReadFile(path); string(got) != head+want+tail {
				t.Fatalf("file:\n%s\nwant:\n%s", got, head+want+tail)
			}
			if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
				t.Fatalf("mode %v", info.Mode())
			}
		})
	}
}

func TestRekeyRefusesWithoutExactlyOneOwnLineOrWithAKnownKey(t *testing.T) {
	own, other := newBlob(t), newBlob(t)
	inv, single := inviteAt(t, "invited", inviteNowFixed.Add(time.Hour))
	twice := newBlob(t)
	before := readLine("office", own) + readLine("alpha", other) + inv +
		readLine("twice", twice) + readLine("twice", newBlob(t)) +
		stationLine("hand", "ssh-ed25519 "+newBlob(t)+" laptop") + stationLine("rsa", "ssh-rsa AAAAB3NzaC1yc2E role=read") +
		"# " + newBlob(t) + "\n"
	_, path := stationFixture(t, before)
	for name, c := range map[string]struct {
		id, key string
		want    error
	}{
		"no line":            {"nobody", newBlob(t), ErrNotRekeyable},
		"an invitation":      {"invited", newBlob(t), ErrNotRekeyable},
		"two lines":          {"twice", newBlob(t), ErrNotRekeyable},
		"another comment":    {"hand", newBlob(t), ErrNotRekeyable},
		"another type":       {"rsa", newBlob(t), ErrNotRekeyable},
		"own key":            {"office", own, ErrKeyInUse},
		"key of a station":   {"office", other, ErrKeyInUse},
		"single-use key":     {"office", single, ErrKeyInUse},
		"key in a comment":   {"office", before[len(before)-len(own)-1 : len(before)-1], ErrKeyInUse},
		"key of a twin line": {"office", twice, ErrKeyInUse},
	} {
		if err := RekeyStation(c.id, c.key, "read"); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	var ae *ArgumentError
	for _, bad := range [][2]string{{"Office", newBlob(t)}, {"office", "AAAA"}, {"office", demoKeyA}, {"office", "ssh-ed25519 " + newBlob(t)}} {
		if err := RekeyStation(bad[0], bad[1], "read"); !errors.As(err, &ae) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != before {
		t.Fatalf("file changed:\n%s", got)
	}
}
