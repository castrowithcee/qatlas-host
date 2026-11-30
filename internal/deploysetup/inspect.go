package deploysetup

import "github.com/castrowithcee/qatlas-host/internal/control"

// ChannelRuleCurrent reports whether the tmpfiles rule file holds the rule of the channel directory, the test
// the plan of the setup uses to decide whether to write it. It reads only.
func (h Host) ChannelRuleCurrent() bool {
	ep := control.DeployEndpoint()
	return !h.differs(tmpfilesConf, tmpfilesRule(ep.Dir, ep.ServiceUser, ep.Group))
}

// ChannelDirCurrent reports whether the channel directory has the owner, group and mode the rule gives it, the
// test the plan of the setup uses to decide whether to run the rule. It reads only.
func (h Host) ChannelDirCurrent() bool {
	ep := control.DeployEndpoint()
	return h.channelDirOK(ep.Dir, ep.ServiceUser, ep.Group)
}
