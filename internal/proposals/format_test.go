package proposals

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestProposalWithoutFormatNumberIsReadAsFormat1AndKept(t *testing.T) {
	h := newHarness(t)
	id, err := h.p.newID()
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"id":"` + id + `","kind":"example","content":{"name":"example-one"},"fingerprint":"` +
		`","submitter_uid":4100,"submitter_name":"example-admin","submitted":"2030-01-01T00:00:00Z","state":"open"}`
	path := h.p.path(id)
	formatnumtest.Seed(t, path, doc)

	if r, err := readRecord(path); err != nil || r.ID != id {
		t.Fatalf("record = %+v, %v", r, err)
	}
	v, err := h.p.List(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	list := v.(control.ProposalListResult)
	if len(list.Proposals) != 1 || list.Proposals[0].ID != id || len(list.Unreadable) != 0 {
		t.Fatalf("list = %+v", list)
	}
	formatnumtest.Unchanged(t, path, doc)
}

func TestUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, build := range map[string]func(id string) string{
		"higher": func(id string) string {
			return `{"schema":5,"id":"` + id + `","kind":"example","added_later":true}`
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			id, err := h.p.newID()
			if err != nil {
				t.Fatal(err)
			}
			doc := build(id)
			path := h.p.path(id)
			formatnumtest.Seed(t, path, doc)

			_, err = readRecord(path)
			formatnumtest.Refused(t, err, path)

			// The others stay usable, the file is neither listed, replaced, pruned nor withdrawn.
			if _, err := h.submit(admin, kindExample, okContent); err != nil {
				t.Fatal(err)
			}
			if err := h.withdraw(admin, id); err == nil {
				t.Fatal("an unreadable proposal was withdrawn")
			}
			h.now = h.now.Add(10 * keep)
			if _, err := h.submit(other, kindExample, okContent); err != nil {
				t.Fatal(err)
			}
			v, err := h.p.List(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			list := v.(control.ProposalListResult)
			for _, p := range list.Proposals {
				if p.ID == id {
					t.Fatal("an unreadable proposal was listed")
				}
			}
			// The readable ones stay listed, and the unreadable one is named instead of missing silently.
			if len(list.Proposals) != 1 {
				t.Fatalf("proposals = %d, want the one readable", len(list.Proposals))
			}
			if len(list.Unreadable) != 1 || list.Unreadable[0].File != path || !strings.Contains(list.Unreadable[0].Error, path) {
				t.Fatalf("unreadable = %+v", list.Unreadable)
			}
			formatnumtest.Unchanged(t, path, doc)
		})
	}
}

func TestProposalsOfFormats1And2AreStillRead(t *testing.T) {
	for _, schema := range []string{"1", "2"} {
		testOldFormat(t, schema)
	}
}

func testOldFormat(t *testing.T, schema string) {
	t.Helper()
	h := newHarness(t)
	id, err := h.p.newID()
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"schema":` + schema + `,"id":"` + id + `","kind":"example","content":{"name":"example-one"},"fingerprint":"` +
		`","submitter_uid":4100,"submitter_name":"example-admin","submitted":"2030-01-01T00:00:00Z","state":"open"}`
	path := h.p.path(id)
	formatnumtest.Seed(t, path, doc)
	if r, err := readRecord(path); err != nil || r.ID != id {
		t.Fatalf("record = %+v, %v", r, err)
	}
	formatnumtest.Unchanged(t, path, doc)
}
