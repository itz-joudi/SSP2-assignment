// Package app contains the application use cases. It orchestrates the domain
// and talks to infrastructure only through ports.
package app

import (
	"context"
	"errors"
	"fmt"

	"southpark/api/internal/domain"
	"southpark/api/internal/ports"
)

// ErrPublishFailed is returned when the message could not be handed to the publisher.
var ErrPublishFailed = errors.New("failed to publish message")

// MessageService implements ports.MessageService.
type MessageService struct {
	publisher ports.MessagePublisher
}

// Compile-time check that MessageService satisfies the inbound port.
var _ ports.MessageService = (*MessageService)(nil)

// NewMessageService creates the service. The publisher is injected, so any
// implementation (RabbitMQ, a fake in tests, ...) can be used.
func NewMessageService(publisher ports.MessagePublisher) *MessageService {
	return &MessageService{publisher: publisher}
}

// Send validates a message and publishes it.
func (s *MessageService) Send(ctx context.Context, author, body string) (domain.Message, error) {
	msg, err := domain.NewMessage(author, body)
	if err != nil {
		return domain.Message{}, err
	}

	if err := s.publisher.Publish(ctx, msg); err != nil {
		return domain.Message{}, fmt.Errorf("%w: %v", ErrPublishFailed, err)
	}

	return msg, nil
}
