package tui

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The stored sizes of the fake backends by backend; the fake struct stays as it is.
var fakeSizes = struct {
	sync.Mutex
	res   map[*fakeBackend]control.StackSizeResult
	reads map[*fakeBackend]int
}{res: map[*fakeBackend]control.StackSizeResult{}, reads: map[*fakeBackend]int{}}

func (f *fakeBackend) StackSizes(_ context.Context, stack string) (control.StackSizeResult, error) {
	fakeSizes.Lock()
	defer fakeSizes.Unlock()
	fakeSizes.reads[f]++
	var out control.StackSizeResult
	for _, s := range fakeSizes.res[f].Sizes {
		if s.Stack == stack {
			out.Sizes = append(out.Sizes, s)
		}
	}
	return out, nil
}

func sizedBackend(low bool) func() *fakeBackend {
	return func() *fakeBackend {
		b := demoBackend()
		free := int64(48 << 30)
		if low {
			free = 3 << 20
		}
		fakeSizes.Lock()
		fakeSizes.res[b] = control.StackSizeResult{Sizes: []control.StackSize{{
			Stack: "demo-stack", Measured: at(30, 14, 30),
			Data:       &control.SizePart{Bytes: 12 << 20},
			Volumes:    []control.VolumeSize{{Key: "db", Volume: "demo-stack_db", SizePart: control.SizePart{Bytes: 2 << 30, AtLeast: true}}},
			Images:     []control.ImageSize{{Image: "registry.example.test/demo/web:1", SizePart: control.SizePart{Bytes: 180 << 20}}},
			LastBackup: &control.BackupSize{ID: "20261029T031000Z-0000000a", Bytes: 1 << 30},
			Expected:   control.ExpectedBackup{SizePart: control.SizePart{Bytes: 1 << 30}, From: control.ExpectedFromBackup},
			Free:       &free, Low: low}}}
		fakeSizes.Unlock()
		return b
	}
}

func TestGoldenDetailSize(t *testing.T) {
	goldenScreens(t, "detail.size", 24, sizedBackend(false), "enter", "end", "pgup", "up", "up", "up", "up")
}

func TestGoldenDetailSizeLow(t *testing.T) {
	goldenScreens(t, "detail.size.low", 24, sizedBackend(true), "enter", "end", "pgup", "up", "up", "up", "up")
}

// The measurement is read when the detail opens and on reload, not when it is drawn.
func TestDetailSizeIsReadOnOpenAndReloadOnly(t *testing.T) {
	b := sizedBackend(false)()
	m := newTestModel(t, goldenLangs["en"], b, wideWidth, 24)
	send(m, "enter", "end", "pgup")
	fakeSizes.Lock()
	opened := fakeSizes.reads[b]
	fakeSizes.Unlock()
	if opened != 1 {
		t.Fatalf("reads after opening = %d", opened)
	}
	m.render()
	m.render()
	send(m, "R")
	fakeSizes.Lock()
	reloaded := fakeSizes.reads[b]
	fakeSizes.Unlock()
	if reloaded != 2 {
		t.Fatalf("reads after reload = %d", reloaded)
	}
}

// A stack without a stored measurement shows no Size section.
func TestDetailWithoutSizesShowsNoSizeSection(t *testing.T) {
	m := newTestModel(t, goldenLangs["en"], demoBackend(), wideWidth, 80)
	send(m, "enter", "end", "pgup")
	if screen := m.render(); strings.Contains(screen, "Next backup expected") {
		t.Fatalf("the detail shows a Size section:\n%s", screen)
	}
}
