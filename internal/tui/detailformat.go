package tui

import (
	"fmt"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"time"
)

// humanSize writes a size in bytes with a binary unit.
func humanSize(n int64) string {
	return tuiparts.HumanSize(n)
}

// formatDuration writes a run's duration: milliseconds below a second, whole seconds above.
func formatDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return d.Round(time.Second).String()
}
