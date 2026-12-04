package service

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestObservedFromReadsTheStepOfTheRunLog(t *testing.T) {
	o := &control.ObserveInfo{Run: "20260504T025500Z-00000001", Variable: "APP_VERSION", ToVersion: "2.0.0"}
	logOf := func(text string, err error) func(string) (string, error) {
		return func(string) (string, error) { return text, err }
	}
	head := "2026-05-04T02:55:00Z step run web at " + "abc" + " (update APP_VERSION 1.9.0 -> 2.0.0)\n2026-05-04T02:55:01Z step backup\n"
	for name, tt := range map[string]struct {
		read func(string) (string, error)
		want string
	}{
		"step named":  {logOf(head, nil), "1.9.0"},
		"group step":  {logOf("x step run web at abc (update APP_VERSION 1.9.0 -> 2.0.0, DB_VERSION 1.9.0 -> 2.0.0)\n", nil), "1.9.0"},
		"other step":  {logOf("x step run web at abc (update DB_VERSION 1 -> 2.0.0)\n", nil), ""},
		"log missing": {logOf("", errors.New("gone")), ""},
	} {
		if got := observedFrom(o, tt.read); got != tt.want {
			t.Errorf("%s: from = %q, want %q", name, got, tt.want)
		}
	}
	if got := observedFrom(&control.ObserveInfo{Run: o.Run}, logOf(head, nil)); got != "" {
		t.Errorf("without a variable: from = %q", got)
	}
}
