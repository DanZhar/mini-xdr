package incident

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type lookupTransport func(*http.Request) (*http.Response, error)

func (f lookupTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type memoryStore struct {
	records map[string]Incident
	writes  int
}

func (s *memoryStore) FindByID(_ context.Context, id int64) (Incident, bool, error) {
	for _, record := range s.records {
		if record.ID == id {
			return record, true, nil
		}
	}
	return Incident{}, false, nil
}

func (s *memoryStore) FindByEventID(_ context.Context, eventID string) (Incident, bool, error) {
	record, exists := s.records[eventID]
	return record, exists, nil
}

func (s *memoryStore) Record(_ context.Context, eventID, value string) (Incident, error) {
	s.writes++
	record := Incident{ID: int64(s.writes), EventID: eventID, URL: value}
	s.records[eventID] = record
	return record, nil
}

func TestEventCorrelation(t *testing.T) {
	const knownURL = "https://known.invalid/Path?a=1&b=2+3"
	lookups := 0
	client := &http.Client{Transport: lookupTransport(func(req *http.Request) (*http.Response, error) {
		lookups++
		if req.Method != http.MethodGet || req.URL.Path != "/indicators/lookup" {
			t.Fatalf("unexpected TI request: %s %s", req.Method, req.URL)
		}
		status, body := http.StatusNotFound, "indicator not found"
		switch req.URL.Query().Get("url") {
		case knownURL:
			status, body = http.StatusOK, fmt.Sprintf(`{"type":"url","value":%q}`, knownURL)
		case "https://broken.invalid":
			status, body = http.StatusInternalServerError, "TI storage unavailable"
		case "https://unknown.invalid":
		default:
			t.Fatalf("unexpected lookup URL: %q", req.URL.Query().Get("url"))
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ti, err := NewTIClient(client, "http://ti.invalid")
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{records: make(map[string]Incident)}
	handler := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), ti, store)

	for _, tt := range []struct {
		name       string
		eventID    string
		url        string
		wantStatus int
	}{
		{"match", "evt-1", "HTTPS://Known.invalid/Path?a=1&b=2+3", http.StatusOK},
		{"repeat", "evt-1", knownURL, http.StatusOK},
		{"conflict", "evt-1", "https://unknown.invalid", http.StatusConflict},
		{"miss", "evt-2", "https://unknown.invalid", http.StatusNoContent},
		{"upstream failure", "evt-3", "https://broken.invalid", http.StatusBadGateway},
		{"invalid URL", "evt-4", "known.invalid", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"event_id":%q,"url":%q}`, tt.eventID, tt.url)
			req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(body))
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", res.Code, tt.wantStatus, res.Body)
			}
			if tt.wantStatus == http.StatusOK {
				var record Incident
				if err := json.Unmarshal(res.Body.Bytes(), &record); err != nil {
					t.Fatal(err)
				}
				if record.ID != 1 || record.EventID != "evt-1" || record.URL != knownURL {
					t.Fatalf("unexpected incident: %+v", record)
				}
			}
		})
	}
	for _, tt := range []struct {
		id         string
		wantStatus int
	}{
		{"1", http.StatusOK},
		{"2", http.StatusNotFound},
		{"bad", http.StatusBadRequest},
		{"0", http.StatusBadRequest},
		{"-1", http.StatusBadRequest},
		{"9223372036854775808", http.StatusBadRequest},
	} {
		t.Run("get incident "+tt.id, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/incidents/"+tt.id, nil)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", res.Code, tt.wantStatus, res.Body)
			}
			if tt.wantStatus == http.StatusOK {
				var record Incident
				if err := json.Unmarshal(res.Body.Bytes(), &record); err != nil {
					t.Fatal(err)
				}
				if want := store.records["evt-1"]; record != want {
					t.Fatalf("got %+v, want %+v", record, want)
				}
			}
		})
	}
	if store.writes != 1 || lookups != 3 {
		t.Fatalf("got %d writes and %d TI lookups, want 1 and 3", store.writes, lookups)
	}
}
