package service

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestRemovalRecordOfAnotherFormatIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("format", removalFormat, `"stack":"demo","source":"one","folder":"demo","deletes_folder":true`) {
		t.Run(name, func(t *testing.T) {
			records := removalRecords{t.TempDir()}
			path := records.path("demo")
			formatnumtest.Seed(t, path, doc)
			_, err := records.load("demo")
			formatnumtest.Refused(t, err, path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}
