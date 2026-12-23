package service

import (
	"errors"
	"testing"
)

func TestProjectLogNamesTheLastLineOfACall(t *testing.T) {
	failed := errors.New("exit status 1")
	for name, tt := range map[string]struct {
		entries []string
		want    string
	}{
		"nothing":     {nil, "exit status 1"},
		"at the end":  {[]string{"run: docker compose up", "output:\nfirst\nlast\n"}, "exit status 1: last"},
		"while live":  {[]string{"run: docker compose up", "output:", "first", "last", ""}, "exit status 1: last"},
		"second call": {[]string{"output:", "first", "run: docker compose ps", "output:\nsecond"}, "exit status 1: second"},
	} {
		l := &projectLog{}
		for _, e := range tt.entries {
			l.Printf("%s", e)
		}
		if got := l.reason(failed); got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}
