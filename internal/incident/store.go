package incident

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errEventConflict = errors.New("event ID already used with a different URL")

type Incident struct {
	ID        int64     `json:"id"`
	EventID   string    `json:"event_id"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) FindByID(ctx context.Context, id int64) (Incident, bool, error) {
	record := Incident{ID: id}
	err := s.pool.QueryRow(ctx, `
		SELECT event_id, url, created_at FROM incidents WHERE id = $1
	`, id).Scan(&record.EventID, &record.URL, &record.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Incident{}, false, nil
	}
	if err != nil {
		return Incident{}, false, fmt.Errorf("find incident by ID: %w", err)
	}
	return record, true, nil
}

func (s *Store) FindByEventID(ctx context.Context, eventID string) (Incident, bool, error) {
	record := Incident{EventID: eventID}
	err := s.pool.QueryRow(ctx, `
		SELECT id, url, created_at FROM incidents WHERE event_id = $1
	`, eventID).Scan(&record.ID, &record.URL, &record.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Incident{}, false, nil
	}
	if err != nil {
		return Incident{}, false, fmt.Errorf("find incident by event ID: %w", err)
	}
	return record, true, nil
}

func (s *Store) Record(ctx context.Context, eventID, value string) (Incident, error) {
	record := Incident{EventID: eventID, URL: value}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO incidents (event_id, url)
		VALUES ($1, $2)
		ON CONFLICT (event_id) DO UPDATE SET event_id = EXCLUDED.event_id
		WHERE incidents.url = EXCLUDED.url
		RETURNING id, created_at
	`, eventID, value).Scan(&record.ID, &record.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Incident{}, errEventConflict
	}
	if err != nil {
		return Incident{}, fmt.Errorf("record incident: %w", err)
	}
	return record, nil
}
