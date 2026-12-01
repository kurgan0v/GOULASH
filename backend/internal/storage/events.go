package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Event is one entry of the journal of a search. Ids grow within a search, so a reader resumes
// after the last id it saw.
type Event struct {
	ID   int64
	At   time.Time
	Kind string
	Data json.RawMessage
}

// AddEvent appends an entry to the journal of a search.
func (db *DB) AddEvent(ctx context.Context, searchID, kind string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encoding a %s event: %w", kind, err)
	}
	if _, err := db.pool.Exec(ctx, `INSERT INTO search_events (search_id, kind, data) VALUES ($1, $2, $3)`,
		searchID, kind, payload); err != nil {
		return fmt.Errorf("recording a %s event of search %s: %w", kind, searchID, err)
	}
	return nil
}

// Events returns at most limit entries of the journal of a search after the id, oldest first.
func (db *DB) Events(ctx context.Context, searchID string, after int64, limit int) ([]Event, error) {
	rows, err := db.pool.Query(ctx, `SELECT id, at, kind, data FROM search_events
		WHERE search_id = $1 AND id > $2 ORDER BY id LIMIT $3`, searchID, after, limit)
	if err != nil {
		return nil, fmt.Errorf("reading the events of search %s: %w", searchID, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Event, error) {
		var e Event
		err := r.Scan(&e.ID, &e.At, &e.Kind, &e.Data)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the events of search %s: %w", searchID, err)
	}
	return out, nil
}
