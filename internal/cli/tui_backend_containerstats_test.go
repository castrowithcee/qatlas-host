package cli

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestEngineBackendContainerStatsReachesTheServiceOfTheStack(t *testing.T) {
	var got control.ContainerStatsArgs
	h := tuiHandlers("system", "web")
	h[control.ContainerStatsCommand] = func(raw json.RawMessage) any {
		_ = json.Unmarshal(raw, &got)
		return control.ContainerStatsResult{Stack: got.Stack}
	}
	startFakeService(t, h)
	res, err := newEngineBackend().ContainerStats(context.Background(), control.ContainerStatsArgs{Stack: "web", Seconds: 86400})
	if err != nil || res.Stack != "web" || got.Seconds != 86400 {
		t.Fatalf("res %+v, args %+v, err %v", res, got, err)
	}
}
