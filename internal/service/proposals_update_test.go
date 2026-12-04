package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func updateHarness(t *testing.T, items ...engine.UpdateItem) *proposalHarness {
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(name string) bool { return name == "web" }
	h.hooks.updateBase = func(string) (*engine.UpdateCheck, string, error) {
		return &engine.UpdateCheck{Items: items}, "abc123", nil
	}
	return h
}

var appItem = engine.UpdateItem{Variable: "APP_VERSION", Image: "example/app", Current: "1.2.0", Selected: "1.4.0", MajorAvailable: "2.1.0", Status: engine.UpdateAvailable}

func TestUpdateVersionProposalIsBoundToVersionAndHead(t *testing.T) {
	h := updateHarness(t, appItem)
	// Without a variable the only one is taken; the highest version within the ceiling and the major one are offered.
	for _, version := range []string{"1.4.0", "2.1.0"} {
		info, err := h.submit(admin, control.ProposalKindUpdateVersion, `{"stack":"web","version":"`+version+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := h.show(info.ID)
		var c control.ProposalUpdateVersion
		if err := json.Unmarshal(got.Content, &c); err != nil {
			t.Fatal(err)
		}
		want := control.ProposalUpdateVersion{Stack: "web", Variable: "APP_VERSION", Version: version,
			Base: control.ProposalUpdateVersionBase{Version: "1.2.0", Head: "abc123"}}
		if c != want {
			t.Fatalf("content = %s", got.Content)
		}
	}
}

func TestUpdateVersionProposalRefusals(t *testing.T) {
	db := engine.UpdateItem{Variable: "DB_VERSION", Current: "5.0.0", Selected: "5.0.0"}
	for name, tc := range map[string]struct {
		items   []engine.UpdateItem
		content string
	}{
		"not offered":             {[]engine.UpdateItem{appItem}, `{"stack":"web","version":"1.3.0"}`},
		"lower than current":      {[]engine.UpdateItem{appItem}, `{"stack":"web","version":"1.0.0"}`},
		"equal to current":        {[]engine.UpdateItem{db}, `{"stack":"web","version":"5.0.0"}`},
		"no version":              {[]engine.UpdateItem{appItem}, `{"stack":"web"}`},
		"several, no variable":    {[]engine.UpdateItem{appItem, db}, `{"stack":"web","version":"1.4.0"}`},
		"unknown variable":        {[]engine.UpdateItem{appItem}, `{"stack":"web","variable":"NOPE","version":"1.4.0"}`},
		"offered for another one": {[]engine.UpdateItem{appItem, db}, `{"stack":"web","variable":"DB_VERSION","version":"1.4.0"}`},
		"not comparable":          {[]engine.UpdateItem{{Variable: "APP_VERSION", Status: engine.UpdateNotComparable, MajorAvailable: "2.0.0"}}, `{"stack":"web","version":"2.0.0"}`},
		"unknown stack":           {[]engine.UpdateItem{appItem}, `{"stack":"other","version":"1.4.0"}`},
		"bad stack name":          {[]engine.UpdateItem{appItem}, `{"stack":"../web","version":"1.4.0"}`},
		"unknown field":           {[]engine.UpdateItem{appItem}, `{"stack":"web","version":"1.4.0","command":"true"}`},
		"base from the submitter": {[]engine.UpdateItem{appItem}, `{"stack":"web","version":"1.4.0","base":{"version":"1.4.0","head":"x"}}`},
		"control characters":      {[]engine.UpdateItem{appItem}, "{\"stack\":\"web\",\"variable\":\"A\\u001b[2J\",\"version\":\"1.4.0\"}"},
	} {
		t.Run(name, func(t *testing.T) {
			h := updateHarness(t, tc.items...)
			_, err := h.submit(admin, control.ProposalKindUpdateVersion, tc.content)
			if codeOf(t, err) != control.CodeInvalid {
				t.Fatalf("err = %v", err)
			}
			if strings.ContainsRune(err.Error(), 0x1b) {
				t.Fatalf("error holds a control character: %q", err)
			}
		})
	}
}

func TestUpdateVersionProposalNeedsAStoredCheckAndHead(t *testing.T) {
	h := updateHarness(t, appItem)
	h.hooks.updateBase = func(string) (*engine.UpdateCheck, string, error) { return nil, "abc123", nil }
	if _, err := h.submit(admin, control.ProposalKindUpdateVersion, `{"stack":"web","version":"1.4.0"}`); codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("no check: %v", err)
	}
	h.hooks.updateBase = func(string) (*engine.UpdateCheck, string, error) {
		return &engine.UpdateCheck{Items: []engine.UpdateItem{appItem}}, "", nil
	}
	if _, err := h.submit(admin, control.ProposalKindUpdateVersion, `{"stack":"web","version":"1.4.0"}`); codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("no head: %v", err)
	}
}
