package incident

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	tidomain "github.com/DanZhar/mini-xdr/internal/ti/domain"
)

type matcher interface {
	Match(ctx context.Context, value string) (bool, error)
}

type incidentStore interface {
	FindByID(ctx context.Context, id int64) (Incident, bool, error)
	FindByEventID(ctx context.Context, eventID string) (Incident, bool, error)
	Record(ctx context.Context, eventID, value string) (Incident, error)
}

func NewHandler(logger *slog.Logger, ti *TIClient, store incidentStore) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	mux.HandleFunc("POST /events", eventsHandler(logger, ti, store))
	mux.HandleFunc("GET /incidents/{id}", getIncidentHandler(logger, store))
	return mux
}

func eventsHandler(logger *slog.Logger, ti matcher, store incidentStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var event struct {
			ID  string `json:"event_id"`
			URL string `json:"url"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
		if err := decoder.Decode(&event); err != nil {
			http.Error(w, "invalid event JSON", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
			http.Error(w, "expected one event", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(event.ID) == "" || len(event.ID) > 128 || strings.ContainsRune(event.ID, 0) {
			http.Error(w, "invalid event_id", http.StatusBadRequest)
			return
		}
		value, err := tidomain.NormalizeURL(event.URL)
		if err != nil {
			http.Error(w, "missing or invalid url", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()

		record, exists, err := store.FindByEventID(ctx, event.ID)
		if err != nil {
			logger.Error("find incident failed", "err", err)
			http.Error(w, "incident lookup failed", http.StatusInternalServerError)
			return
		}
		if exists {
			if record.URL != value {
				http.Error(w, errEventConflict.Error(), http.StatusConflict)
				return
			}
			writeIncident(w, logger, record)
			return
		}

		matched, err := ti.Match(ctx, value)
		if err != nil {
			logger.Error("TI lookup failed", "err", err)
			http.Error(w, "TI lookup failed", http.StatusBadGateway)
			return
		}
		if !matched {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		record, err = store.Record(ctx, event.ID, value)
		if errors.Is(err, errEventConflict) {
			http.Error(w, errEventConflict.Error(), http.StatusConflict)
			return
		}
		if err != nil {
			logger.Error("save incident failed", "err", err)
			http.Error(w, "incident storage failed", http.StatusInternalServerError)
			return
		}
		writeIncident(w, logger, record)
	}
}

func writeIncident(w http.ResponseWriter, logger *slog.Logger, record Incident) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(record); err != nil {
		logger.Error("write incident response", "err", err)
	}
}
