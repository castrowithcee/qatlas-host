package securitystore

import (
	"context"
	"time"
)

// Ban is one ban of a blocking tool: Jail is the jail of fail2ban or the scenario of CrowdSec. Time is read, not
// stored by SeeBans: the first look that saw the ban.
type Ban struct {
	Tool    string    `json:"tool"`
	Jail    string    `json:"jail"`
	Address string    `json:"address"`
	Time    time.Time `json:"time"`
}

// SeeBans records the bans active at at: one that is new opens a row, one that is no longer active closes its row
// unless keep says the tool could not be read completely. A ban that stays active is not touched, so it counts once.
func (s *Store) SeeBans(ctx context.Context, at time.Time, active []Ban, keep func(Ban) bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	have := map[[3]string]bool{}
	for _, b := range active {
		have[[3]string{b.Tool, b.Jail, b.Address}] = true
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO ban (tool, jail, address, first_seen) VALUES (?, ?, ?, ?)",
			b.Tool, b.Jail, b.Address, at.Unix()); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, tool, jail, address FROM ban WHERE gone_at IS NULL")
	if err != nil {
		return err
	}
	var gone []int64
	for rows.Next() {
		var id int64
		var b Ban
		if err := rows.Scan(&id, &b.Tool, &b.Jail, &b.Address); err != nil {
			_ = rows.Close()
			return err
		}
		if !have[[3]string{b.Tool, b.Jail, b.Address}] && (keep == nil || !keep(b)) {
			gone = append(gone, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()
	for _, id := range gone {
		if _, err := tx.ExecContext(ctx, "UPDATE ban SET gone_at = ? WHERE id = ?", at.Unix(), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// BansBetween returns the bans that began after from and up to to, oldest first.
func (s *Store) BansBetween(ctx context.Context, from, to time.Time) ([]Ban, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT tool, jail, address, first_seen FROM ban WHERE first_seen > ? AND first_seen <= ? ORDER BY first_seen, id",
		from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Ban
	for rows.Next() {
		var b Ban
		var ts int64
		if err := rows.Scan(&b.Tool, &b.Jail, &b.Address, &ts); err != nil {
			return nil, err
		}
		b.Time = time.Unix(ts, 0).UTC()
		out = append(out, b)
	}
	return out, rows.Err()
}
