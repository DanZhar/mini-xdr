package incident

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreRecord(t *testing.T) {
	dsn := os.Getenv("INCIDENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("INCIDENT_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	store := NewStore(pool)
	eventID := fmt.Sprintf("test-event-%d", time.Now().UnixNano())
	const value = "https://test.invalid"
	first, err := store.Record(ctx, eventID, value)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == 0 || first.EventID != eventID || first.URL != value || first.CreatedAt.IsZero() {
		t.Fatalf("unexpected saved incident: %+v", first)
	}
	replayed, err := store.Record(ctx, eventID, value)
	if err != nil || replayed.ID != first.ID || replayed.EventID != first.EventID ||
		replayed.URL != first.URL || !replayed.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("repeat Record: got %+v and %v, want %+v", replayed, err, first)
	}
	if _, err := store.Record(ctx, eventID, value+"/other"); !errors.Is(err, errEventConflict) {
		t.Fatalf("Record different URL: got %v, want conflict", err)
	}
	found, ok, err := store.FindByEventID(ctx, eventID)
	if err != nil || !ok || found.ID != first.ID || found.EventID != first.EventID ||
		found.URL != first.URL || !found.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("FindByEventID: got %+v, %v, %v, want %+v", found, ok, err, first)
	}
	if _, ok, err := store.FindByEventID(ctx, eventID+"-missing"); err != nil || ok {
		t.Fatalf("FindByEventID for unknown ID: got %v and %v", ok, err)
	}
	found, ok, err = store.FindByID(ctx, first.ID)
	if err != nil || !ok || found.ID != first.ID || found.EventID != first.EventID ||
		found.URL != first.URL || !found.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("FindByID: got %+v, %v, %v, want %+v", found, ok, err, first)
	}
	if _, ok, err := store.FindByID(ctx, -first.ID); err != nil || ok {
		t.Fatalf("FindByID for unknown ID: got %v and %v", ok, err)
	}
}
