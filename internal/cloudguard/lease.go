package cloudguard

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Lease struct {
	guard          *Guard
	id             uuid.UUID
	reserved       int64
	BytesPerSecond int
}

// Acquire reserves before reading. Only the short admission transaction holds a lock.
// Every active slot gets a fixed fraction of the aggregate background rate.
func (g *Guard) Acquire(ctx context.Context, kind string, size int64) (*Lease, error) {
	var l *Lease
	err := pgx.BeginFunc(ctx, g.db, func(tx pgx.Tx) error {
		var err error
		l, err = g.AcquireTx(ctx, tx, uuid.New(), kind, size)
		return err
	})
	if err != nil {
		return nil, err
	}
	return l, nil
}

// AcquireTx reserves atomically with the business job. No lease is taken on an empty queue.
func (g *Guard) AcquireTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, kind string, size int64) (*Lease, error) {
	if size < 0 {
		return nil, ErrBudget
	}
	l := &Lease{guard: g, id: id, reserved: size}
	if _, err := tx.Exec(ctx, "SELECT FROM cloud_guard FOR UPDATE"); err != nil {
		return nil, err
	}
	s, err := read(ctx, tx)
	if err != nil {
		return nil, err
	}
	if s.Reason != "" {
		return nil, ErrWait
	}
	c := s.Config
	if c.Enabled {
		if len(s.Active) >= c.Concurrency {
			return nil, ErrWait
		}
		if size > int64(c.DailyGB)*1e9-s.Used-s.Reserved {
			return nil, ErrBudget
		}
		l.BytesPerSecond = c.Mbps * 125000 / c.Concurrency
	}
	if _, err = tx.Exec(ctx, "DELETE FROM cloud_guard_leases WHERE expires<=now()"); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `WITH d AS (SELECT `+today+` AS day), u AS (
 UPDATE cloud_guard SET usage_day=d.day,used_bytes=(CASE WHEN usage_day=d.day THEN used_bytes ELSE 0 END)+$1 FROM d RETURNING usage_day)
 INSERT INTO cloud_guard_leases(id,kind,expires,usage_day,reserved) SELECT $2,$3,now()+interval '90 seconds',usage_day,$1 FROM u`, size, l.id, kind)
	return l, err
}

// Active extends an unexpired ticket only. A lost ticket never resumes reading.
func (l *Lease) Active(ctx context.Context) bool {
	if !l.guard.Allowed(ctx) {
		return false
	}
	tag, err := l.guard.db.Exec(ctx, `UPDATE cloud_guard_leases SET expires=now()+interval '90 seconds' WHERE id=$1 AND expires>now() AND usage_day=`+today, l.id)
	return err == nil && tag.RowsAffected() == 1
}

// End cannot refund a newer ticket or a prior day's balance.
func (l *Lease) End(used int64) error {
	if used < 0 || used > l.reserved {
		return ErrBudget
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return pgx.BeginFunc(ctx, l.guard.db, func(tx pgx.Tx) error {
		return EndTx(ctx, tx, l.id, used)
	})
}

// EndTx releases only the ticket whose business result was accepted.
func EndTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, used int64) error {
	if _, err := tx.Exec(ctx, "SELECT FROM cloud_guard FOR UPDATE"); err != nil {
		return err
	}
	t, err := tx.Exec(ctx, `WITH old AS (DELETE FROM cloud_guard_leases WHERE id=$1 AND $2::bigint BETWEEN 0 AND reserved AND expires>now() RETURNING usage_day,reserved)
 UPDATE cloud_guard g SET used_bytes=used_bytes-CASE WHEN g.usage_day=old.usage_day THEN old.reserved-$2 ELSE 0 END FROM old`, id, used)
	if err == nil && t.RowsAffected() == 0 {
		return ErrChanged
	}
	return err
}

// Take waits for a free slot between chunks. A paused transfer keeps its local
// file and job heartbeat, but never holds a slot or DB connection while waiting.
func (g *Guard) Take(ctx context.Context, kind string, n int64, heartbeat func() error) (*Lease, error) {
	for {
		l, err := g.Acquire(ctx, kind, n)
		if !errors.Is(err, ErrWait) && !errors.Is(err, ErrBudget) {
			return l, err
		}
		if heartbeat != nil {
			if err = heartbeat(); err != nil {
				return nil, err
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(4 * time.Second):
		}
	}
}

// Transfer never converts an already triggered browser job into a second download.
// A managed task keeps its identity even if the protection switch changes later.
func (g *Guard) Transfer(ctx context.Context, id int64, enabled bool) (uuid.UUID, error) {
	var key uuid.UUID
	err := g.db.QueryRow(ctx, `UPDATE cloud_download_tasks SET
 guard_transfer=CASE WHEN $2 AND download_triggered_at IS NULL THEN gen_random_uuid() ELSE guard_transfer END,
 download_triggered_at=CASE WHEN $2 THEN coalesce(download_triggered_at,now()) ELSE download_triggered_at END
 WHERE id=$1 AND status='ready' AND NOT cloud_only RETURNING coalesce(guard_transfer,'00000000-0000-0000-0000-000000000000')`, id, enabled).Scan(&key)
	return key, err
}
