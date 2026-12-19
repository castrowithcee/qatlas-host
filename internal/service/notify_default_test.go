package service_test

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// defaultInstanceEvents are the events of a channel added without any: all but the opt-in ones.
func defaultInstanceEvents() []string {
	return slices.DeleteFunc(slices.Clone(notifier.AllEvents), func(e string) bool { return slices.Contains(notifier.OptInEvents, e) })
}
