package client

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestARequestCarriesTheCallerOfItsContextAndTheFirstOneStays(t *testing.T) {
	t.Setenv("SUDO_UID", "1000")
	ctx := WithCaller(context.Background(), true, false)
	req, err := request(WithCaller(ctx, false, true), "status", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := req.Caller; c.SudoUID != 1000 || c.Terminal == nil || !*c.Terminal || c.Agent {
		t.Fatalf("caller = %+v", c)
	}
	req, _ = request(context.Background(), "status", nil)
	if req.Caller != (control.Caller{}) {
		t.Fatalf("a request without a caller claims %+v", req.Caller)
	}
}
