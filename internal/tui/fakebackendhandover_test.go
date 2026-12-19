package tui

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// handoversKey is where the fake keeps the handovers it lists: in proposalContents, under a key no proposal id has.
const handoversKey = "handovers:"

// setHandovers makes the list of the handovers of b, newest first.
func setHandovers(b *fakeBackend, list []control.HandoverInfo) {
	raw, _ := json.Marshal(list)
	if b.proposalContents == nil {
		b.proposalContents = map[string]string{}
	}
	b.proposalContents[handoversKey] = string(raw)
}

func (f *fakeBackend) HandoverList(context.Context) (control.HandoverListResult, error) {
	f.count("handovers")
	if err := f.fail("handovers", ""); err != nil {
		return control.HandoverListResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var res control.HandoverListResult
	_ = json.Unmarshal([]byte(f.proposalContents[handoversKey]), &res.Handovers)
	return res, nil
}
