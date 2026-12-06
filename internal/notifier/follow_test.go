package notifier

import (
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestFollowIsOwnChannelsWithoutAFileAndKeepsWhatIsSet(t *testing.T) {
	dir := t.TempDir()
	f, err := OpenFollow(dir)
	if err != nil {
		t.Fatal(err)
	}
	if on, err := f.FollowsHost(); err != nil || on {
		t.Fatalf("without a file = %v, %v", on, err)
	}
	for _, want := range []bool{true, false} {
		if err := f.Set(want); err != nil {
			t.Fatal(err)
		}
		if on, err := f.FollowsHost(); err != nil || on != want {
			t.Fatalf("after Set(%v) = %v, %v", want, on, err)
		}
	}
	if errs := CheckFormats(dir); len(errs) != 0 {
		t.Fatalf("CheckFormats = %v", errs)
	}
}

func TestFollowUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", followSchema, `"follow_host":true`) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, FollowFile)
			formatnumtest.Seed(t, path, doc)
			f, err := OpenFollow(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.FollowsHost()
			formatnumtest.Refused(t, err, path)
			formatnumtest.Refused(t, f.Set(false), path)
			formatnumtest.Unchanged(t, path, doc)
			if errs := CheckFormats(dir); len(errs) != 1 {
				t.Fatalf("CheckFormats = %v", errs)
			}
		})
	}
}
