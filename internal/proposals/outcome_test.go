package proposals

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestOnlyARecordWithAnOutcomeIsFormat4(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	r := record{ID: "h-0000000000000000", State: control.ProposalApplied, Submitted: time.Unix(0, 0).UTC()}
	for want, outcome := range map[string]*control.ProposalProfileOutcome{`"schema":3`: nil, `"schema":4`: {Aligned: 1}} {
		r.Outcome = outcome
		if err := s.save(r); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(s.path(r.ID))
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("%s not in %s, %v", want, data, err)
		}
		if _, err := readRecord(s.path(r.ID)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOnlyTheRestOfAProfileIsFormat5(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	r := record{ID: "h-0000000000000000", Kind: control.ProposalKindStationProfile, State: control.ProposalOpen, Submitted: time.Unix(0, 0).UTC()}
	for content, want := range map[string]string{`{"layer":"role","profile":""}`: `"schema":3`, `{"layer":"role","profile":"","order":"0123"}`: `"schema":5`} {
		r.Content = []byte(content)
		if err := s.save(r); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(s.path(r.ID))
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("%s not in %s, %v", want, data, err)
		}
		if _, err := readRecord(s.path(r.ID)); err != nil {
			t.Fatal(err)
		}
	}
}
