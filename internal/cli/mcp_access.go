package cli

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// isNoAccess tells a refusal of the services because the user may not use them.
func isNoAccess(err error) bool {
	var remote *control.Error
	if errors.As(err, &remote) {
		return remote.Code == control.CodeNoAccess || remote.Code == control.CodeNotAdmin
	}
	return errors.Is(err, client.ErrNoAccess)
}

// mcpAccess is what the two services answered to one question of the calling user.
type mcpAccess struct {
	host, deploy error
	// noDeploy: the deploy service of the system engine is not set up, so it was not asked.
	noDeploy bool
}

func readMCPAccess(ctx context.Context) mcpAccess {
	ctx = mcpContext(ctx)
	a := mcpAccess{host: call(ctx, hostEndpoint(), control.StatusCommand, nil, nil), noDeploy: !deployInstalled()}
	if !a.noDeploy {
		a.deploy = call(ctx, serviceEndpoint(), control.StatusCommand, nil, nil)
	}
	return a
}

// denied answers the refusal when a service refused the user and none answered; a service that does not run says
// nothing about access.
func (a mcpAccess) denied() error {
	switch {
	case a.host == nil, a.deploy == nil && !a.noDeploy:
		return nil
	case isNoAccess(a.host):
		return a.host
	case isNoAccess(a.deploy):
		return a.deploy
	}
	return nil
}

// mcpContext marks every request of the server as coming from an agent over MCP, without a terminal.
func mcpContext(ctx context.Context) context.Context {
	return client.WithCaller(client.WithOrigin(ctx, control.OriginMCP), false, true)
}
