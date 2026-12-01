package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"goulash/internal/supplier"
)

// Supplier is a ranked supplier of a search as one visitor sees it.
type Supplier struct {
	ID       string
	SearchID string
	Position int
	supplier.Ranked
	// Saved is the visitor's shortlist entry, nil when the supplier is not on it.
	Saved *Saved
}

// ShortlistStatus is where the conversation with a saved supplier stands.
type ShortlistStatus string

// The states of a shortlist entry.
const (
	New         ShortlistStatus = "new"
	Contacted   ShortlistStatus = "contacted"
	Negotiating ShortlistStatus = "negotiating"
	Rejected    ShortlistStatus = "rejected"
)

// Valid reports whether s is one of the states.
func (s ShortlistStatus) Valid() bool {
	switch s {
	case New, Contacted, Negotiating, Rejected:
		return true
	}
	return false
}

// MaxNote is the longest note, in characters.
const MaxNote = 2000

// Saved is a visitor's entry for a supplier.
type Saved struct {
	Status    ShortlistStatus
	Note      string
	UpdatedAt time.Time
}

// ShortlistItem is a saved supplier with the search it was found in.
type ShortlistItem struct {
	Supplier
	Category string
	Region   string
}

func scanSupplier(row pgx.Row, extra ...any) (Supplier, error) {
	var (
		s      Supplier
		card   []byte
		status *string
		note   *string
		at     *time.Time
	)
	dest := append([]any{&s.ID, &s.SearchID, &s.Position, &card, &status, &note, &at}, extra...)
	if err := row.Scan(dest...); err != nil {
		return Supplier{}, err
	}
	if err := json.Unmarshal(card, &s.Ranked); err != nil {
		return Supplier{}, fmt.Errorf("decoding the card of supplier %s: %w", s.ID, err)
	}
	if status != nil {
		s.Saved = &Saved{Status: ShortlistStatus(*status), Note: *note, UpdatedAt: *at}
	}
	return s, nil
}

// Suppliers returns the suppliers of a search best first, with the visitor's entries.
func (db *DB) Suppliers(ctx context.Context, v Visitor, searchID string) ([]Supplier, error) {
	rows, err := db.pool.Query(ctx, `SELECT p.id, p.search_id, p.position, p.card, l.status, l.note, l.updated_at
		FROM suppliers p LEFT JOIN shortlist l ON l.supplier_id = p.id AND l.visitor = $1
		WHERE p.search_id = $2 ORDER BY p.position`, v[:], searchID)
	if err != nil {
		return nil, fmt.Errorf("reading the suppliers of search %s: %w", searchID, err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Supplier, error) { return scanSupplier(r) })
	if err != nil {
		return nil, fmt.Errorf("reading the suppliers of search %s: %w", searchID, err)
	}
	return out, nil
}

// Save puts a supplier on the visitor's shortlist or changes its entry.
func (db *DB) Save(ctx context.Context, v Visitor, supplierID string, status ShortlistStatus, note string) (Saved, error) {
	var s Saved
	err := db.pool.QueryRow(ctx, `INSERT INTO shortlist (visitor, supplier_id, status, note) VALUES ($1, $2, $3, $4)
		ON CONFLICT (visitor, supplier_id) DO UPDATE SET status = excluded.status, note = excluded.note, updated_at = now()
		RETURNING status, note, updated_at`, v[:], supplierID, status, note).Scan(&s.Status, &s.Note, &s.UpdatedAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" {
		return Saved{}, ErrNotFound
	}
	if err != nil {
		return Saved{}, fmt.Errorf("saving supplier %s: %w", supplierID, err)
	}
	return s, nil
}

// Unsave takes a supplier off the visitor's shortlist; taking off one that is not there is not an
// error.
func (db *DB) Unsave(ctx context.Context, v Visitor, supplierID string) error {
	if _, err := db.pool.Exec(ctx, `DELETE FROM shortlist WHERE visitor = $1 AND supplier_id = $2`, v[:], supplierID); err != nil {
		return fmt.Errorf("removing supplier %s from the shortlist: %w", supplierID, err)
	}
	return nil
}

// Shortlist returns the visitor's saved suppliers, most recently changed first.
func (db *DB) Shortlist(ctx context.Context, v Visitor, limit int) ([]ShortlistItem, error) {
	rows, err := db.pool.Query(ctx, `SELECT p.id, p.search_id, p.position, p.card, l.status, l.note, l.updated_at,
		s.category, s.region
		FROM shortlist l JOIN suppliers p ON p.id = l.supplier_id JOIN searches s ON s.id = p.search_id
		WHERE l.visitor = $1 ORDER BY l.updated_at DESC LIMIT $2`, v[:], limit)
	if err != nil {
		return nil, fmt.Errorf("reading the shortlist: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ShortlistItem, error) {
		var it ShortlistItem
		var err error
		it.Supplier, err = scanSupplier(r, &it.Category, &it.Region)
		return it, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the shortlist: %w", err)
	}
	return out, nil
}
