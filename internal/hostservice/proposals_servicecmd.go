package hostservice

import (
	"encoding/json"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// normalizeHostServiceCmd checks a proposal of kind host-storage-clean or hook-service-refresh: it has no member.
// A refresh is refused while the receiver is not set up, because the command would change nothing then. It runs
// and changes nothing.
func normalizeHostServiceCmd(kind string, content json.RawMessage, hookSetUp func() bool) (any, *control.Error) {
	if err := proposals.NormalizeNoMembers(kind, content); err != nil {
		return nil, err
	}
	if kind == control.ProposalKindHostStorageClean {
		return control.ProposalStorageClean{}, nil
	}
	if hookSetUp == nil || !hookSetUp() {
		return nil, proposals.Invalid("the webhook receiver is not set up, so there is nothing to refresh")
	}
	return control.ProposalHookRefresh{}, nil
}
