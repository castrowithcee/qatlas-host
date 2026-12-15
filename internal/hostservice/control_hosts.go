package hostservice

import "github.com/castrowithcee/qatlas-host/internal/control"

// controlHosts answers control.hosts from the results in memory, after a round when asked to refresh.
func (s *server) controlHosts(c *call) (any, error) {
	var a control.HostsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	return s.hosts.Hosts(a.Refresh)
}
