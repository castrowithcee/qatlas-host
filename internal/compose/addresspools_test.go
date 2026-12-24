package compose

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestARunWithoutAFreeAddressRangeNamesTheCauseAndTheWayOut(t *testing.T) {
	st, joins := joinedStack(t)
	for name, output := range map[string]string{
		"older Docker": "failed to create network demo_default: Error response from daemon: could not find an available, non-overlapping IPv4 address pool among the defaults to assign to the network",
		"newer Docker": "failed to create network demo_default: Error response from daemon: all predefined address pools have been fully subscribed",
	} {
		run := func(on string, x *Executor) {
			x.Runner = funcRunner(func(c Command) (Result, error) {
				if strings.Contains(strings.Join(c.Args, " "), on) {
					return Result{Output: []byte(output)}, &ExitError{Code: 1}
				}
				return Result{}, nil
			})
			err := x.Up(context.Background(), st, &fakeLog{})
			var exit *ExitError
			if err == nil || !errors.As(err, &exit) {
				t.Fatalf("%s, %s: %v", name, on, err)
			}
			for _, want := range []string{"no free address range", "docker network prune", "default-address-pools"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s, %s: %q does not name %q", name, on, err, want)
				}
			}
		}
		run("up -d", &Executor{})
		if err := joins.Set(st, "web"); err != nil {
			t.Fatal(err)
		}
		run("network create", &Executor{Joins: joins})
	}
	exit := &ExitError{Code: 1}
	if got := explainAddressPools("port is already allocated", exit); got != error(exit) {
		t.Errorf("another failure became %v", got)
	}
}
