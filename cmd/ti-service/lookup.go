package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/DanZhar/mini-xdr/internal/ti/domain"
	"github.com/DanZhar/mini-xdr/internal/ti/storage"
)

type urlLookup interface {
	LookupURL(ctx context.Context, value string) (domain.Indicator, error)
}

func lookupURLHandler(logger *slog.Logger, store urlLookup) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := domain.NormalizeURL(r.URL.Query().Get("url"))
		if err != nil {
			http.Error(w, "missing or invalid url parameter", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		indicator, err := store.LookupURL(ctx, value)
		if errors.Is(err, storage.ErrIndicatorNotFound) {
			http.Error(w, "indicator not found", http.StatusNotFound)
			return
		}
		if err != nil {
			logger.Error("lookup URL indicator failed", "err", err)
			http.Error(w, "indicator lookup failed", http.StatusInternalServerError)
			return
		}

		response := struct {
			Type      domain.IndicatorType `json:"type"`
			Value     string               `json:"value"`
			FirstSeen time.Time            `json:"first_seen"`
			LastSeen  time.Time            `json:"last_seen"`
		}{
			Type:      indicator.Type,
			Value:     indicator.Value,
			FirstSeen: indicator.FirstSeen,
			LastSeen:  indicator.LastSeen,
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			logger.Error("write URL indicator response", "err", err)
		}
	}
}
