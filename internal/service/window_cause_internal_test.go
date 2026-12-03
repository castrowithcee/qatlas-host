package service

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func TestCheckFailureNamesVariableImageHostAndCause(t *testing.T) {
	it := engine.UpdateItem{Variable: "APP_VERSION", Image: "registry.example.test/demo/app", Status: engine.UpdateError, Error: "the registry reported a server error"}
	want := "APP_VERSION: the registry reported a server error (registry.example.test/demo/app on registry.example.test)"
	if got := checkFailure(it); got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
	if got := checkFailure(engine.UpdateItem{Variable: "V", Image: "bad ref", Error: "x"}); got != "V: x (bad ref)" {
		t.Errorf("unparsable image: %q", got)
	}
}

func TestNothingToUpdateNamesVariableAndCause(t *testing.T) {
	check := engine.UpdateCheck{Items: []engine.UpdateItem{{Variable: "APP_VERSION", Status: engine.UpdateError, Error: "the registry did not answer in time"}}}
	got := nothingToUpdate(check)
	if !strings.Contains(got, "APP_VERSION") || !strings.Contains(got, "did not answer in time") {
		t.Errorf("skip reason = %q", got)
	}
}
