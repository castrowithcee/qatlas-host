package service

import (
	"context"
	"time"
)

// limitsEvery is the time between two assessments of the limits for the warning.
const limitsEvery = 5 * time.Minute

// warnLimits reports the containers near a limit, once for each container, resource and limit while the situation
// lasts, see containermetrics.Store.Unnoticed. It assesses the limits every limitsEvery and, at once, in the
// reading in which the limit of the processes refused one, and never from the last assessment of the stack lists,
// which may be a minute old.
func (m *metricsSampler) warnLimits(ctx context.Context, now time.Time, refused bool) error {
	if m.Limits == nil || m.Warn == nil {
		return nil
	}
	if d := now.Sub(m.assessed); !refused && !m.assessed.IsZero() && d >= 0 && d < limitsEvery {
		return nil
	}
	m.assessed = now
	list, err := m.Limits.assessWith(ctx, true)
	if err != nil {
		return err
	}
	fresh, err := m.Store.Unnoticed(ctx, now, list)
	if err != nil {
		return err
	}
	for _, n := range fresh {
		m.Warn(n)
	}
	return nil
}
