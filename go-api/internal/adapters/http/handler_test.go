package http

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"southpark/api/internal/app"
	"southpark/api/internal/domain"
)

// fakeService is a stub implementation of ports.MessageService.
type fakeService struct {
	err error
}

func (f *fakeService) Send(_ context.Context, author, body string) (domain.Message, error) {
	if f.err != nil {
		return domain.Message{}, f.err
	}
	return domain.NewMessage(author, body)
}

func TestHandleMessages(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		body       string
		serviceErr error
		wantStatus int
		wantInBody string
	}{
		{"valid message", http.MethodPost, `{"author":"Cartman","body":"Respect my authoritah!"}`, nil, http.StatusAccepted, "Respect my authoritah!"},
		{"invalid JSON", http.MethodPost, `{"author":"Cartman",`, nil, http.StatusBadRequest, "invalid JSON"},
		{"empty body", http.MethodPost, ``, nil, http.StatusBadRequest, "must not be empty"},
		{"wrong type", http.MethodPost, `{"author":123,"body":"x"}`, nil, http.StatusBadRequest, "author"},
		{"unknown field", http.MethodPost, `{"author":"Kyle","body":"x","extra":1}`, nil, http.StatusBadRequest, "unknown field"},
		{"missing author", http.MethodPost, `{"body":"Hello"}`, nil, http.StatusBadRequest, "author"},
		{"missing body", http.MethodPost, `{"author":"Kenny"}`, nil, http.StatusBadRequest, "body"},
		{"wrong method", http.MethodGet, ``, nil, http.StatusMethodNotAllowed, "POST"},
		{"broker down", http.MethodPost, `{"author":"Stan","body":"Dude"}`, fmt.Errorf("%w: boom", app.ErrPublishFailed), http.StatusServiceUnavailable, "unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewHandler(&fakeService{err: tt.serviceErr})
			req := httptest.NewRequest(tt.method, "/messages", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			h.Routes().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.wantInBody) {
				t.Errorf("body %q does not contain %q", rec.Body.String(), tt.wantInBody)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	h := NewHandler(&fakeService{})
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
