package incident

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"
)

func getIncidentHandler(logger *slog.Logger, store incidentStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "invalid incident id", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		record, found, err := store.FindByID(ctx, id)
		if err != nil {
			logger.Error("find incident by ID failed", "err", err)
			http.Error(w, "incident lookup failed", http.StatusInternalServerError)
			return
		}
		if !found {
			http.Error(w, "incident not found", http.StatusNotFound)
			return
		}
		writeIncident(w, logger, record)
	}
}
