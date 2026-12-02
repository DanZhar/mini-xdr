package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/DanZhar/mini-xdr/internal/ti/domain"
	"github.com/DanZhar/mini-xdr/internal/ti/storage"
)

type lookupFunc func(context.Context, string) (domain.Indicator, error)

func (f lookupFunc) LookupURL(ctx context.Context, value string) (domain.Indicator, error) {
	return f(ctx, value)
}

func TestLookupURLHandler(t *testing.T) {
	const raw = "HTTPS://Example.invalid/Case?a=1&b=2+3"
	const normalized = "https://example.invalid/Case?a=1&b=2+3"
	firstSeen := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	lastSeen := firstSeen.Add(time.Hour)

	for _, tt := range []struct {
		name       string
		input      string
		storeErr   error
		wantStatus int
	}{
		{"found", raw, nil, http.StatusOK},
		{"missing URL parameter", "", nil, http.StatusBadRequest},
		{"malformed URL", "example.invalid", nil, http.StatusBadRequest},
		{"not found", raw, storage.ErrIndicatorNotFound, http.StatusNotFound},
		{"storage error", raw, errors.New("db unavailable"), http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := lookupFunc(func(_ context.Context, value string) (domain.Indicator, error) {
				if tt.wantStatus == http.StatusBadRequest {
					t.Fatal("lookup called for invalid URL")
				}
				if value != normalized {
					t.Fatalf("lookup URL = %q, want %q", value, normalized)
				}
				return domain.Indicator{
					Type: domain.TypeURL, Value: value, FirstSeen: firstSeen, LastSeen: lastSeen,
				}, tt.storeErr
			})
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			req := httptest.NewRequest(http.MethodGet, "/indicators/lookup?url="+url.QueryEscape(tt.input), nil)
			res := httptest.NewRecorder()
			lookupURLHandler(logger, store).ServeHTTP(res, req)

			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantStatus)
			}
			if res.Code != http.StatusOK {
				return
			}
			if got := res.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			var body map[string]string
			if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["type"] != "url" || body["value"] != normalized ||
				body["first_seen"] != firstSeen.Format(time.RFC3339) ||
				body["last_seen"] != lastSeen.Format(time.RFC3339) {
				t.Fatalf("unexpected response: %v", body)
			}
		})
	}
}
