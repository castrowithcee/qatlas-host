package service_test

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// noEngine is a container engine without volumes and images.
type noEngine struct{}

func (noEngine) VolumeNames(context.Context, stacks.Stack) (map[string]string, error) {
	return map[string]string{}, nil
}
func (noEngine) ImageRefs(context.Context, stacks.Stack) ([]string, error) { return nil, nil }
func (noEngine) VolumeMountpoint(context.Context, string) (string, error)  { return "", io.EOF }
func (noEngine) ImageSize(context.Context, string) (int64, error)          { return 0, io.EOF }

func withSizes(t *testing.T) func(*service.Config) {
	t.Helper()
	store, err := stacksize.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := &stacksize.Measurer{Engine: noEngine{}, BackupDir: t.TempDir(), Free: func(string) (uint64, error) { return 1 << 20, nil }}
	svc := stacksize.New(m, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return func(c *service.Config) { c.Sizes = svc }
}

func TestStackSizeMeasureAndGetThroughTheChannel(t *testing.T) {
	h := boundWith(t, &fakeDeployer{}, map[string]string{"plain-stack/data/blob": strings.Repeat("x", 300)}, withSizes(t))
	if got := sizesOf(t, h, control.StackSizeGetCommand, control.StackSizeArgs{}); len(got) != 0 {
		t.Fatalf("before any measurement: %+v", got)
	}
	res := sizesOf(t, h, control.StackSizeMeasureCommand, control.StackSizeArgs{Stack: "plain-stack"})
	if len(res) != 1 {
		t.Fatalf("res = %+v", res)
	}
	m := res[0]
	if m.Stack != "plain-stack" || m.Data == nil || m.Data.Bytes != 300 || m.Measured.IsZero() {
		t.Fatalf("measurement = %+v", m)
	}
	if m.Free == nil || *m.Free != 1<<20 {
		t.Fatalf("free = %v", m.Free)
	}
	for _, args := range []control.StackSizeArgs{{}, {Stack: "plain-stack"}} {
		if got := sizesOf(t, h, control.StackSizeGetCommand, args); len(got) != 1 || got[0].Data.Bytes != 300 {
			t.Fatalf("get %+v = %+v", args, got)
		}
	}
	if got := sizesOf(t, h, control.StackSizeGetCommand, control.StackSizeArgs{Stack: "other-stack"}); len(got) != 0 {
		t.Fatalf("get of another stack = %+v", got)
	}
}

// sizesOf calls a size command and returns its measurements.
func sizesOf(t *testing.T, h *harness, command string, args control.StackSizeArgs) []control.StackSize {
	t.Helper()
	var res control.StackSizeResult
	if err := h.call(command, args, &res); err != nil {
		t.Fatalf("%s %+v: %v", command, args, err)
	}
	return res.Sizes
}

func TestStackSizeRefusals(t *testing.T) {
	h := boundWith(t, &fakeDeployer{}, nil, withSizes(t))
	if err := h.call(control.StackSizeMeasureCommand, control.StackSizeArgs{Stack: "no-such-stack"}, nil); codeOf(t, err) != control.CodeNoSuchStack {
		t.Fatalf("unknown stack: %v", err)
	}
	if err := h.call(control.StackSizeMeasureCommand, control.StackSizeArgs{Stack: "../x"}, nil); codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("bad name: %v", err)
	}
	if err := h.call(control.StackSizeMeasureCommand, control.StackSizeArgs{}, nil); codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("no name: %v", err)
	}
	plain := bound(t, &fakeDeployer{})
	for _, command := range []string{control.StackSizeGetCommand, control.StackSizeMeasureCommand} {
		if err := plain.call(command, control.StackSizeArgs{Stack: "plain-stack"}, nil); codeOf(t, err) != control.CodeNoSizes {
			t.Fatalf("%s without sizes: %v", command, err)
		}
	}
}

// sizeReads are the size commands with arguments for the read-access test.
func sizeReads() map[string][]any {
	return map[string][]any{
		control.StackSizeGetCommand:     {control.StackSizeArgs{}},
		control.StackSizeMeasureCommand: {control.StackSizeArgs{Stack: "plain-stack"}},
	}
}
