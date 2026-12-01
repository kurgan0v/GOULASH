package storage

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

// Counter is the state of one rate-limit counter after a hit.
type Counter struct {
	Hits int
	// RetryAfter is how long until the window ends.
	RetryAfter time.Duration
}

// Hit counts one event for key in a fixed window on the database clock: the first hit after the window has passed starts a new one that ends window later.
func (db *DB) Hit(ctx context.Context, key string, window time.Duration) (Counter, error) {
	return hit(ctx, db.pool, key, window)
}

// HitFunc counts one event of key in a window, like DB.Hit.
type HitFunc func(ctx context.Context, key string, window time.Duration) (Counter, error)

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func hit(ctx context.Context, q queryRower, key string, window time.Duration) (Counter, error) {
	var (
		c    Counter
		left float64
	)
	err := q.QueryRow(ctx, `INSERT INTO rate_limits AS r (key, hits, resets_at)
		VALUES ($1, 1, now() + $2::bigint * interval '1 microsecond')
		ON CONFLICT (key) DO UPDATE SET
			hits = CASE WHEN r.resets_at <= now() THEN 1 ELSE r.hits + 1 END,
			resets_at = CASE WHEN r.resets_at <= now() THEN excluded.resets_at ELSE r.resets_at END
		RETURNING hits, extract(epoch FROM resets_at - now())`, []byte(key), window.Microseconds()).Scan(&c.Hits, &left)
	if err != nil {
		return Counter{}, fmt.Errorf("counting a rate-limited event: %w", err)
	}
	c.RetryAfter = time.Duration(math.Ceil(max(left, 0))) * time.Second
	return c, nil
}

// PruneLimits deletes the counters whose window has passed.
func (db *DB) PruneLimits(ctx context.Context) error {
	if _, err := db.pool.Exec(ctx, `DELETE FROM rate_limits WHERE resets_at <= now()`); err != nil {
		return fmt.Errorf("pruning rate limits: %w", err)
	}
	return nil
}
