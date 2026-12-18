package compose

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestCreateServicesStartsNothingAndNamesOnlyTheServices(t *testing.T) {
	r := &fakeRunner{}
	if err := (&Deployer{Exec: &Executor{Runner: r}}).CreateServices(context.Background(), newStack(t, false), []string{"db", "cache"}, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if line := strings.Join(r.calls[0].Args, " "); len(r.calls) != 1 || !strings.HasSuffix(line, " up --no-start --no-deps -- db cache") {
		t.Fatalf("calls = %q", line)
	}
}

func TestExistingVolumesComparesWholeNames(t *testing.T) {
	d := &Deployer{Exec: &Executor{Runner: funcRunner(func(c Command) (Result, error) {
		_, err := io.WriteString(c.Stdout, "shop_db\nshop_files_old\n")
		return Result{}, err
	})}}
	got, err := d.ExistingVolumes(context.Background(), []string{"shop_files", "shop_db"}, &fakeLog{})
	if err != nil || !slices.Equal(got, []string{"shop_db"}) {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestCreateStackCreatesEverythingAndStartsNothing(t *testing.T) {
	r := &fakeRunner{}
	if err := (&Deployer{Exec: &Executor{Runner: r}}).CreateStack(context.Background(), newStack(t, false), &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if line := strings.Join(r.calls[0].Args, " "); len(r.calls) != 1 || !strings.HasSuffix(line, " up --no-start") {
		t.Fatalf("calls = %q", line)
	}
}
