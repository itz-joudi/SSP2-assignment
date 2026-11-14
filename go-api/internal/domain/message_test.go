package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNewMessage(t *testing.T) {
	tests := []struct {
		name    string
		author  string
		body    string
		wantErr error
	}{
		{"valid", "Cartman", "Respect my authoritah!", nil},
		{"trims whitespace", "  Kyle ", "  Dude! ", nil},
		{"missing author", "", "Hello", ErrMissingAuthor},
		{"blank author", "   ", "Hello", ErrMissingAuthor},
		{"missing body", "Kenny", "", ErrMissingBody},
		{"body too long", "Stan", strings.Repeat("a", MaxBodyLength+1), ErrBodyTooLong},
		{"body at max length", "Stan", strings.Repeat("a", MaxBodyLength), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := NewMessage(tt.author, tt.body)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			if msg.ID == "" {
				t.Error("expected an ID to be generated")
			}
			if msg.Author != strings.TrimSpace(tt.author) || msg.Body != strings.TrimSpace(tt.body) {
				t.Errorf("unexpected message content: %+v", msg)
			}
			if msg.CreatedAt.IsZero() {
				t.Error("expected CreatedAt to be set")
			}
		})
	}
}

func TestMessageTopic(t *testing.T) {
	tests := map[string]string{
		"Cartman":      "messages.cartman",
		"Mr. Garrison": "messages.mr__garrison",
		"Butters":      "messages.butters",
	}
	for author, want := range tests {
		if got := (Message{Author: author}).Topic(); got != want {
			t.Errorf("Topic() for %q = %q, want %q", author, got, want)
		}
	}
}
