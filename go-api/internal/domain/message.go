// Package domain contains the core business model of the South Park
// messaging system. It has no dependencies on other layers or on
// infrastructure (HTTP, RabbitMQ, ...).
package domain

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxBodyLength is the maximum number of characters a message body may contain.
const MaxBodyLength = 280

// Domain errors. Adapters translate these into transport-specific responses.
var (
	ErrMissingAuthor = errors.New("field 'author' is required")
	ErrMissingBody   = errors.New("field 'body' is required")
	ErrBodyTooLong   = errors.New("field 'body' must be at most 280 characters")
)

// Message is a message sent by a South Park resident.
type Message struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// NewMessage validates the input and creates a new Message.
func NewMessage(author, body string) (Message, error) {
	author = strings.TrimSpace(author)
	body = strings.TrimSpace(body)

	if author == "" {
		return Message{}, ErrMissingAuthor
	}
	if body == "" {
		return Message{}, ErrMissingBody
	}
	if utf8.RuneCountInString(body) > MaxBodyLength {
		return Message{}, ErrBodyTooLong
	}

	return Message{
		ID:        newID(),
		Author:    author,
		Body:      body,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}, nil
}

// Topic returns the routing topic for this message, e.g. "messages.cartman".
// Characters other than letters and digits are replaced by '_' so the
// author can never break the dot-separated topic structure.
func (m Message) Topic() string {
	var b strings.Builder
	for _, r := range strings.ToLower(m.Author) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return "messages." + b.String()
}

func newID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
