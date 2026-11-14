// Package http is the driving adapter that exposes the application over HTTP.
package http

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"southpark/api/internal/app"
	"southpark/api/internal/domain"
	"southpark/api/internal/ports"
)

const maxRequestBytes = 1 << 20 // 1 MB

// sendMessageRequest is the JSON body accepted by POST /messages.
type sendMessageRequest struct {
	Author string `json:"author"`
	Body   string `json:"body"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// Handler translates HTTP requests into calls on the MessageService port.
type Handler struct {
	service ports.MessageService
}

// NewHandler creates the HTTP adapter.
func NewHandler(service ports.MessageService) *Handler {
	return &Handler{service: service}
}

// Routes returns the router with all endpoints registered.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/messages", h.handleMessages)
	mux.HandleFunc("/health", h.handleHealth)
	return mux
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{"method not allowed, use POST"})
		return
	}

	var req sendMessageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{err.Error()})
		return
	}

	msg, err := h.service.Send(r.Context(), req.Author, req.Body)
	switch {
	case err == nil:
		writeJSON(w, http.StatusAccepted, msg)
	case errors.Is(err, domain.ErrMissingAuthor),
		errors.Is(err, domain.ErrMissingBody),
		errors.Is(err, domain.ErrBodyTooLong):
		writeJSON(w, http.StatusBadRequest, errorResponse{err.Error()})
	case errors.Is(err, app.ErrPublishFailed):
		log.Printf("publish failed: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{"message broker unavailable, try again later"})
	default:
		log.Printf("unexpected error: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{"internal server error"})
	}
}

// decodeJSON decodes exactly one JSON object into dst and returns a
// user-friendly error for malformed input.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return errors.New("request body must not be empty")
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			return errors.New("invalid JSON")
		case errors.As(err, &typeErr):
			return errors.New("invalid JSON: field '" + typeErr.Field + "' must be a string")
		case errors.As(err, &maxErr):
			return errors.New("request body too large")
		default:
			return errors.New("invalid JSON: " + err.Error())
		}
	}

	if dec.More() {
		return errors.New("invalid JSON: body must contain a single JSON object")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
