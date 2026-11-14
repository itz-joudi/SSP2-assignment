package app

import (
	"context"
	"errors"
	"testing"

	"southpark/api/internal/domain"
)

// fakePublisher is an in-memory implementation of ports.MessagePublisher.
type fakePublisher struct {
	published []domain.Message
	err       error
}

func (f *fakePublisher) Publish(_ context.Context, msg domain.Message) error {
	if f.err != nil {
		return f.err
	}
	f.published = append(f.published, msg)
	return nil
}

func TestSend_PublishesValidMessage(t *testing.T) {
	pub := &fakePublisher{}
	svc := NewMessageService(pub)

	msg, err := svc.Send(context.Background(), "Cartman", "Respect my authoritah!")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pub.published) != 1 {
		t.Fatalf("expected 1 published message, got %d", len(pub.published))
	}
	if pub.published[0].ID != msg.ID {
		t.Error("published message does not match returned message")
	}
}

func TestSend_InvalidMessageIsNotPublished(t *testing.T) {
	pub := &fakePublisher{}
	svc := NewMessageService(pub)

	_, err := svc.Send(context.Background(), "", "Hello")
	if !errors.Is(err, domain.ErrMissingAuthor) {
		t.Fatalf("expected ErrMissingAuthor, got %v", err)
	}
	if len(pub.published) != 0 {
		t.Error("invalid message should not be published")
	}
}

func TestSend_PublisherError(t *testing.T) {
	pub := &fakePublisher{err: errors.New("broker down")}
	svc := NewMessageService(pub)

	_, err := svc.Send(context.Background(), "Kenny", "Mmmph mmph!")
	if !errors.Is(err, ErrPublishFailed) {
		t.Fatalf("expected ErrPublishFailed, got %v", err)
	}
}
