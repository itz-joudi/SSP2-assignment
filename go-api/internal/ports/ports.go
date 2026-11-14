// Package ports defines the interfaces (ports) through which the application
// core talks to the outside world, and through which the outside world
// talks to the application core.
package ports

import (
	"context"

	"southpark/api/internal/domain"
)

// MessageService is the inbound (driving) port. Driving adapters such as the
// HTTP handler use it to trigger the "send a message" use case.
type MessageService interface {
	Send(ctx context.Context, author, body string) (domain.Message, error)
}

// MessagePublisher is the outbound (driven) port. The application core uses it
// to publish messages without knowing which message broker is behind it.
type MessagePublisher interface {
	Publish(ctx context.Context, msg domain.Message) error
}
