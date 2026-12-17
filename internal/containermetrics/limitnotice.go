package containermetrics

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Notice is a resource of a container near its limit that no warning was sent for yet.
type Notice struct {
	Container ContainerLimits
	Near      Near
}

// noticeKey is what a warning is for: a resource of a container under the limit that is set now.
type noticeKey struct {
	stack, container string
	resource         Resource
	limit            float64
}

// Unnoticed returns the resources near a limit in list that no warning was recorded for, and records them: one
// warning for each container, resource and limit while the situation lasts. A record whose situation ended, or
// whose container is gone or has another limit now, is deleted, so the next time the container is near its limit
// it is a new warning. list must be the whole assessment, not a part of it.
func (s *Store) Unnoticed(ctx context.Context, now time.Time, list []ContainerLimits) ([]Notice, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rs, err := tx.QueryContext(ctx, `SELECT stack, container, resource, limit_value FROM `+noticeTable)
	if err != nil {
		return nil, fmt.Errorf("read the limit warnings: %w", err)
	}
	recorded := map[noticeKey]bool{}
	for rs.Next() {
		var k noticeKey
		if err := rs.Scan(&k.stack, &k.container, &k.resource, &k.limit); err != nil {
			_ = rs.Close()
			return nil, err
		}
		recorded[k] = true
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return nil, err
	}
	var out []Notice
	for _, c := range list {
		for _, n := range c.Near {
			k := noticeKey{c.Stack, c.Container, n.Resource, n.Limit}
			if !recorded[k] { // not recorded before
				out = append(out, Notice{Container: c, Near: n})
			}
			delete(recorded, k)
			if _, err := tx.ExecContext(ctx, `INSERT INTO `+noticeTable+` (stack, container, resource, limit_value, ts) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (stack, container, resource, limit_value) DO UPDATE SET ts = excluded.ts`,
				k.stack, k.container, string(k.resource), k.limit, now.UTC().Unix()); err != nil {
				return nil, fmt.Errorf("store the limit warning: %w", err)
			}
		}
	}
	for k := range recorded {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+noticeTable+` WHERE stack = ? AND container = ? AND resource = ? AND limit_value = ?`,
			k.stack, k.container, string(k.resource), k.limit); err != nil {
			return nil, fmt.Errorf("forget the limit warning: %w", err)
		}
	}
	return out, tx.Commit()
}
