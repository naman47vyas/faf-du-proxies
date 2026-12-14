package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is a Store backed by a Postgres table.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// Migrate creates the collectors table if it doesn't already exist.
func (s *PostgresStore) Migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS collectors (
			id             TEXT PRIMARY KEY,
			endpoint       TEXT NOT NULL,
			labels         JSONB NOT NULL DEFAULT '{}'::jsonb,
			registered_at  TIMESTAMPTZ NOT NULL,
			last_heartbeat TIMESTAMPTZ NOT NULL
		)`)
	return err
}

func (s *PostgresStore) Register(ctx context.Context, id, endpoint string, labels map[string]string) (Collector, error) {
	if labels == nil {
		labels = map[string]string{}
	}
	labelsJSON, err := json.Marshal(labels)
	if err != nil {
		return Collector{}, err
	}

	now := time.Now().UTC()
	_, err = s.pool.Exec(ctx, `
		INSERT INTO collectors (id, endpoint, labels, registered_at, last_heartbeat)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (id) DO UPDATE SET
			endpoint       = EXCLUDED.endpoint,
			labels         = EXCLUDED.labels,
			registered_at  = EXCLUDED.registered_at,
			last_heartbeat = EXCLUDED.last_heartbeat
	`, id, endpoint, labelsJSON, now)
	if err != nil {
		return Collector{}, err
	}

	return Collector{ID: id, Endpoint: endpoint, Labels: labels, RegisteredAt: now, LastHeartbeat: now}, nil
}

func (s *PostgresStore) Heartbeat(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE collectors SET last_heartbeat = $2 WHERE id = $1`, id, time.Now().UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) Get(ctx context.Context, id string) (View, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, endpoint, labels, registered_at, last_heartbeat
		FROM collectors WHERE id = $1`, id)

	c, err := scanCollector(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return View{}, ErrNotFound
		}
		return View{}, err
	}
	return toView(c), nil
}

func (s *PostgresStore) List(ctx context.Context) ([]View, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, endpoint, labels, registered_at, last_heartbeat
		FROM collectors ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	views := []View{}
	for rows.Next() {
		c, err := scanCollector(rows)
		if err != nil {
			return nil, err
		}
		views = append(views, toView(c))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return views, nil
}

func (s *PostgresStore) Deregister(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM collectors WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCollector(row rowScanner) (Collector, error) {
	var c Collector
	var labelsJSON []byte
	if err := row.Scan(&c.ID, &c.Endpoint, &labelsJSON, &c.RegisteredAt, &c.LastHeartbeat); err != nil {
		return Collector{}, err
	}
	if len(labelsJSON) > 0 {
		if err := json.Unmarshal(labelsJSON, &c.Labels); err != nil {
			return Collector{}, err
		}
	}
	return c, nil
}

func toView(c Collector) View {
	status := StatusHealthy
	if time.Since(c.LastHeartbeat) > HeartbeatTimeout {
		status = StatusUnhealthy
	}
	return View{Collector: c, Status: status}
}
