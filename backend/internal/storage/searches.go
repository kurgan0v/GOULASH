package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"goulash/internal/supplier"
)

// Status is the state of a search.
type Status string

// The states of a search.
const (
	Running Status = "running"
	Done    Status = "done"
	Failed  Status = "failed"
)

// Search is one search for suppliers.
type Search struct {
	ID         string
	Category   string
	Region     string
	Status     Status
	Stage      string
	Found      int
	Checked    int
	ErrorCode  string
	Advice     *supplier.Advice
	Costs      Costs
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// Costs is what a search cost by service, in US dollars. The model's cost is what OpenRouter
// charged; the maps and the web are estimated from the tariffs of Apify and Tavily.
type Costs struct {
	ModelUSD float64 `json:"model_usd"`
	MapsUSD  float64 `json:"maps_usd"`
	WebUSD   float64 `json:"web_usd"`
}

// Total is the cost of the search.
func (c Costs) Total() float64 { return c.ModelUSD + c.MapsUSD + c.WebUSD }

// Visitor is the SHA-256 of the random value in a visitor's cookie.
type Visitor [32]byte

const searchColumns = `s.id, s.category, s.region, s.status, s.stage, s.found, s.checked,
	coalesce(s.error_code, ''), s.advice, s.costs, s.created_at, s.finished_at`

func scanSearch(row pgx.Row) (Search, error) {
	var (
		s      Search
		advice []byte
		costs  []byte
	)
	err := row.Scan(&s.ID, &s.Category, &s.Region, &s.Status, &s.Stage, &s.Found, &s.Checked,
		&s.ErrorCode, &advice, &costs, &s.CreatedAt, &s.FinishedAt)
	if err != nil {
		return Search{}, err
	}
	if err := json.Unmarshal(costs, &s.Costs); err != nil {
		return Search{}, fmt.Errorf("decoding the costs of search %s: %w", s.ID, err)
	}
	if advice != nil {
		s.Advice = new(supplier.Advice)
		if err := json.Unmarshal(advice, s.Advice); err != nil {
			return Search{}, fmt.Errorf("decoding the advice of search %s: %w", s.ID, err)
		}
	}
	return s, nil
}

// StartOrJoin gives the visitor a search of category in region. A search of the same query key
// that is running or finished after freshSince is joined, so a popular query is paid for once.
// Otherwise admit is asked whether a new search may start, which is where the paid budget is
// spent: its error is returned as is and nothing is stored. When it allows, a new running search
// is created and started is true, and the caller must run it.
func (db *DB) StartOrJoin(ctx context.Context, v Visitor, queryKey, category, region string, freshSince time.Time,
	admit func(context.Context) error) (s Search, started bool, err error) {
	var refused error
	err = pgx.BeginTxFunc(ctx, db.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		// Two visitors asking the same thing at once must not both pay for it.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", queryKey); err != nil {
			return err
		}
		s, err = scanSearch(tx.QueryRow(ctx, `SELECT `+searchColumns+` FROM searches s
			WHERE s.query_key = $1 AND s.status <> 'failed' AND s.created_at > $2
			ORDER BY s.created_at DESC LIMIT 1`, queryKey, freshSince))
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if refused = admit(ctx); refused != nil {
				return refused
			}
			started = true
			s, err = scanSearch(tx.QueryRow(ctx, `INSERT INTO searches AS s (query_key, category, region)
				VALUES ($1, $2, $3) RETURNING `+searchColumns, queryKey, category, region))
			if err != nil {
				return err
			}
		case err != nil:
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO visitor_searches (visitor, search_id) VALUES ($1, $2)
			ON CONFLICT (visitor, search_id) DO UPDATE SET created_at = now()`, v[:], s.ID)
		return err
	})
	if refused != nil {
		return Search{}, false, refused
	}
	if err != nil {
		return Search{}, false, fmt.Errorf("starting a search: %w", err)
	}
	return s, started, nil
}

// SetProgress records what a running search is doing.
func (db *DB) SetProgress(ctx context.Context, id, stage string, found, checked int) error {
	if _, err := db.pool.Exec(ctx, `UPDATE searches SET stage = $2, found = $3, checked = $4
		WHERE id = $1 AND status = 'running'`, id, stage, found, checked); err != nil {
		return fmt.Errorf("recording the progress of search %s: %w", id, err)
	}
	return nil
}

// Finish stores the ranked suppliers and the advice of a search and marks it done.
func (db *DB) Finish(ctx context.Context, id string, ranked []supplier.Ranked, advice *supplier.Advice, costs Costs) error {
	err := pgx.BeginTxFunc(ctx, db.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		for i, r := range ranked {
			card, err := json.Marshal(r)
			if err != nil {
				return err
			}
			batch.Queue(`INSERT INTO suppliers (search_id, position, score, card) VALUES ($1, $2, $3, $4)`,
				id, i+1, r.Score, card)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		var adviceJSON []byte
		if advice != nil {
			var err error
			if adviceJSON, err = json.Marshal(advice); err != nil {
				return err
			}
		}
		costsJSON, err := json.Marshal(costs)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE searches SET status = 'done', stage = 'done', advice = $2,
			costs = $3, cost_usd = $4, finished_at = now() WHERE id = $1 AND status = 'running'`,
			id, adviceJSON, costsJSON, costs.Total())
		if err == nil && tag.RowsAffected() != 1 {
			err = fmt.Errorf("search %s is not running", id)
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("finishing search %s: %w", id, err)
	}
	return nil
}

// Fail marks a running search failed with a code the interface explains.
func (db *DB) Fail(ctx context.Context, id, code string, costs Costs) error {
	costsJSON, err := json.Marshal(costs)
	if err != nil {
		return err
	}
	if _, err := db.pool.Exec(ctx, `UPDATE searches SET status = 'failed', stage = 'failed', error_code = $2,
		costs = $3, cost_usd = $4, finished_at = now() WHERE id = $1 AND status = 'running'`,
		id, code, costsJSON, costs.Total()); err != nil {
		return fmt.Errorf("failing search %s: %w", id, err)
	}
	return nil
}

// FailInterrupted fails the searches a stopped process left running. Called at start, when no
// search of this process runs yet.
func (db *DB) FailInterrupted(ctx context.Context) (int64, error) {
	tag, err := db.pool.Exec(ctx, `UPDATE searches SET status = 'failed', stage = 'failed',
		error_code = 'interrupted', finished_at = now() WHERE status = 'running'`)
	if err != nil {
		return 0, fmt.Errorf("failing interrupted searches: %w", err)
	}
	return tag.RowsAffected(), nil
}

// GetSearch returns a search by its ID.
func (db *DB) GetSearch(ctx context.Context, id string) (Search, error) {
	s, err := scanSearch(db.pool.QueryRow(ctx, `SELECT `+searchColumns+` FROM searches s WHERE s.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Search{}, ErrNotFound
	}
	if err != nil {
		return Search{}, fmt.Errorf("reading search %s: %w", id, err)
	}
	return s, nil
}

// History returns the latest searches of the visitor, newest first.
func (db *DB) History(ctx context.Context, v Visitor, limit int) ([]Search, error) {
	rows, err := db.pool.Query(ctx, `SELECT `+searchColumns+` FROM visitor_searches vs
		JOIN searches s ON s.id = vs.search_id WHERE vs.visitor = $1
		ORDER BY vs.created_at DESC LIMIT $2`, v[:], limit)
	if err != nil {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Search, error) { return scanSearch(r) })
	if err != nil {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	return out, nil
}
