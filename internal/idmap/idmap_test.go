package idmap

import "testing"

func TestParseSingleRange(t *testing.T) {
	m, err := Parse("         0     100000      65536\n")
	if err != nil || len(m) != 1 || m[0] != (Range{0, 100000, 65536}) {
		t.Fatalf("map = %v, %v", m, err)
	}
	d, err := Parse("0 0 4294967295")
	if err != nil || !d.Equal(Default()) {
		t.Fatalf("default = %v, %v", d, err)
	}
}

func TestParseMergesConsecutiveRangesOnly(t *testing.T) {
	// The rootless layout: own ID 0 maps to the owner, 1.. to the sub range.
	m, err := Parse("0 1000 1\n1 100000 65536\n")
	if err != nil || len(m) != 2 {
		t.Fatalf("map = %v, %v", m, err)
	}
	// Ranges that continue each other on both sides are one range, whatever order they are in.
	a, err := Parse("65536 165536 100\n0 100000 65536\n")
	if err != nil || len(a) != 1 || a[0] != (Range{0, 100000, 65636}) {
		t.Fatalf("merged = %v, %v", a, err)
	}
	b, _ := Parse("0 100000 65636")
	if !a.Equal(b) {
		t.Fatal("equal mappings differ")
	}
	// Consecutive inside but not outside stays two ranges.
	c, err := Parse("0 100000 10\n10 300000 10\n")
	if err != nil || len(c) != 2 || c.Equal(b) {
		t.Fatalf("split = %v, %v", c, err)
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	for _, in := range []string{"", "\n", "0 0", "0 0 x", "0 0 0", "-1 0 1", "0 0 1 1", "0 0 10\n5 20 10", "18446744073709551615 0 2"} {
		if m, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %v, want error", in, m)
		}
	}
}

func TestEmptyMapEqualsNothing(t *testing.T) {
	if (Map{}).Equal(Map{}) || Default().Equal(nil) {
		t.Fatal("an empty map must never be equal")
	}
}

func TestOutside(t *testing.T) {
	m, err := Parse("0 1000 1\n1 100000 65536\n")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id   uint64
		want uint64
		ok   bool
	}{
		{0, 1000, true},        // container root is the instance user
		{1, 100000, true},      // first of the range
		{1234, 101233, true},   // inside
		{65536, 165535, true},  // last of the range
		{65537, 0, false},      // one past the end
		{4294967294, 0, false}, // far outside
	}
	for _, c := range cases {
		if got, ok := m.Outside(c.id); got != c.want || ok != c.ok {
			t.Fatalf("Outside(%d) = %d, %v; want %d, %v", c.id, got, ok, c.want, c.ok)
		}
	}
	if got, ok := Default().Outside(4294967294); got != 4294967294 || !ok {
		t.Fatalf("default maps %d, %v", got, ok)
	}
	if _, ok := Default().Outside(4294967295); ok {
		t.Fatal("the all-ones ID is not mapped")
	}
}

func TestInsideIsTheWayBack(t *testing.T) {
	m, err := ParseArg("0:1000:1,1:100000:65536")
	if err != nil || m.Arg() != "0:1000:1,1:100000:65536" {
		t.Fatal(m, err)
	}
	for _, id := range []uint64{0, 1, 999, 65536} {
		out, _ := m.Outside(id)
		if in, ok := m.Inside(out); !ok || in != id {
			t.Errorf("%d became %d, %v", id, in, ok)
		}
	}
	for _, id := range []uint64{0, 999, 1001, 99999, 165536} {
		if in, ok := m.Inside(id); ok {
			t.Errorf("%d is in no range, got %d", id, in)
		}
	}
}

func TestCheckRefusesWhatNoNamespaceHas(t *testing.T) {
	for _, bad := range []string{"", "0:1000:0", "0:1000", "0:4294967295:1", "0:1:4294967295", "0:18446744073709551615:1", "0:1000:5,9:1004:5", "0:1:5,4:100:5", "a:b:c"} {
		if m, err := ParseArg(bad); err == nil {
			t.Errorf("%q gave %v", bad, m)
		}
	}
}

func TestCovers(t *testing.T) {
	own := []Range{{Outside: 1000, Count: 1}, {Outside: 100000, Count: 100}, {Outside: 100100, Count: 100}}
	for arg, want := range map[string]bool{"0:1000:1,1:100000:200": true, "0:1000:1,1:100000:201": false, "0:0:1": false, "0:1000:2": false, "0:100050:100": true} {
		m, err := ParseArg(arg)
		if err != nil {
			t.Fatal(err)
		}
		if Covers(own, m) != want {
			t.Errorf("%s: want %v", arg, want)
		}
	}
}
