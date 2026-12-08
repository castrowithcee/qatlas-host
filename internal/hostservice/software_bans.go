package hostservice

import (
	"cmp"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
)

// softwareBans reads the bans of fail2ban through the root helper, which alone may open its socket. Another
// blocking tool adds its own entry in Tools and its bans here.
func (s *server) softwareBans(c *call) (any, error) {
	if len(c.args) > 0 && string(c.args) != "null" && string(c.args) != "{}" {
		return nil, badRequest()
	}
	ctx, cancel := helperContext()
	defer cancel()
	res, err := s.helper.Fail2banBans(ctx)
	if err != nil {
		return nil, s.helperError(err)
	}
	state := control.BanStateOK
	switch res.State {
	case roothelper.Fail2banNotInstalled:
		state = control.BanStateNotInstalled
	case roothelper.Fail2banNotRunning:
		state = control.BanStateNotRunning
	}
	if len(res.Bans) > maxHelperBans {
		res.Bans, res.Truncated = res.Bans[:maxHelperBans], true
	}
	out := control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: control.BanToolFail2ban, State: state}},
		Bans: []control.SoftwareBan{}, Skipped: res.Skipped, Truncated: res.Truncated}
	for _, b := range res.Bans {
		out.Bans = append(out.Bans, control.SoftwareBan{Tool: control.BanToolFail2ban, Jail: maskText(b.Jail),
			Address: maskText(b.Address), Since: b.Since, Until: b.Until})
	}
	slices.SortStableFunc(out.Bans, func(a, b control.SoftwareBan) int {
		return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Jail, b.Jail), cmp.Compare(a.Address, b.Address))
	})
	return out, nil
}
