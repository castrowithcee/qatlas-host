package envfile

import (
	"errors"
	"testing"
)

func TestSetOrAppendAddsAMissingLine(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		appended       bool
	}{
		{"empty", "", "A=demo/app:1.0.2\n", true},
		{"no final line end", "B=1", "B=1\nA=demo/app:1.0.2\n", true},
		{"final line end", "B=1\n", "B=1\nA=demo/app:1.0.2\n", true},
		{"replaces", "A=old # note\nB=1\n", "A=demo/app:1.0.2 # note\nB=1\n", false},
	} {
		got, appended, err := SetOrAppend([]byte(tc.in), "A", "demo/app:1.0.2")
		if err != nil || string(got) != tc.want || appended != tc.appended {
			t.Errorf("%s: %q, %v, %v", tc.name, got, appended, err)
		}
	}
	for _, bad := range []string{" x", "a #b", "'q", "a\nb"} {
		if got, _, err := SetOrAppend([]byte("B=1\n"), "A", bad); err == nil {
			t.Errorf("value %q was appended: %q", bad, got)
		}
	}
	if _, _, err := SetOrAppend([]byte("A=1\nA=2\n"), "A", "x"); err == nil {
		t.Error("a duplicate was accepted")
	}
}

func TestRemoveDeletesTheLineOfTheVariable(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"B=1\nA=x\nC=2\n", "B=1\nC=2\n"},
		{"B=1\nA=x", "B=1\n"},
		{"A=x\r\nB=1\r\n", "B=1\r\n"},
		{"A=x\n", ""},
	} {
		if got, err := Remove([]byte(tc.in), "A"); err != nil || string(got) != tc.want {
			t.Errorf("%q: %q, %v", tc.in, got, err)
		}
	}
	if _, err := Remove([]byte("B=1\n"), "A"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	if _, err := Remove([]byte("A=1\nA=2\n"), "A"); err == nil {
		t.Error("a duplicate was removed")
	}
}
