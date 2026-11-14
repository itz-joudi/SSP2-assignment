// Package rabbitmq is the driven adapter that implements ports.MessagePublisher
// on top of RabbitMQ.
package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"southpark/api/internal/domain"
	"southpark/api/internal/ports"
)

// Config describes the RabbitMQ topology used by the publisher.
type Config struct {
	URL        string // e.g. amqp://guest:guest@rabbitmq:5672/
	Exchange   string // topic exchange name, e.g. "southpark"
	Queue      string // queue name, e.g. "southpark_messages"
	BindingKey string // topic pattern binding queue to exchange, e.g. "messages.#"
}

// Publisher publishes domain messages as JSON to a RabbitMQ topic exchange.
type Publisher struct {
	cfg  Config
	conn *amqp.Connection
	ch   *amqp.Channel
	mu   sync.Mutex // amqp channels are not safe for concurrent publishing
}

// Compile-time check that Publisher satisfies the outbound port.
var _ ports.MessagePublisher = (*Publisher)(nil)

// NewPublisher connects to RabbitMQ (retrying while the broker starts up) and
// declares the exchange, queue and binding.
func NewPublisher(cfg Config, attempts int, delay time.Duration) (*Publisher, error) {
	p := &Publisher{cfg: cfg}
	var err error
	for i := 1; i <= attempts; i++ {
		if err = p.connect(); err == nil {
			return p, nil
		}
		log.Printf("RabbitMQ not ready (attempt %d/%d): %v", i, attempts, err)
		time.Sleep(delay)
	}
	return nil, fmt.Errorf("connect to RabbitMQ: %w", err)
}

// connect opens a connection + channel and declares the topology.
func (p *Publisher) connect() error {
	conn, err := amqp.Dial(p.cfg.URL)
	if err != nil {
		return err
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return fmt.Errorf("open channel: %w", err)
	}
	if err := declareTopology(ch, p.cfg); err != nil {
		ch.Close()
		conn.Close()
		return err
	}

	p.conn, p.ch = conn, ch
	log.Printf("connected to RabbitMQ: exchange=%q (topic) -> queue=%q via %q", p.cfg.Exchange, p.cfg.Queue, p.cfg.BindingKey)
	return nil
}

func declareTopology(ch *amqp.Channel, cfg Config) error {
	if err := ch.ExchangeDeclare(cfg.Exchange, amqp.ExchangeTopic, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange: %w", err)
	}
	if _, err := ch.QueueDeclare(cfg.Queue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare queue: %w", err)
	}
	if err := ch.QueueBind(cfg.Queue, cfg.BindingKey, cfg.Exchange, false, nil); err != nil {
		return fmt.Errorf("bind queue: %w", err)
	}
	return nil
}

// Publish sends the message to the topic exchange using the message's topic
// (e.g. "messages.cartman") as routing key.
func (p *Publisher) Publish(ctx context.Context, msg domain.Message) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	p.mu.Lock()
	defer p.mu.Unlock()

	// Reconnect lazily if the broker was restarted since the last publish.
	if p.conn == nil || p.conn.IsClosed() || p.ch.IsClosed() {
		log.Println("RabbitMQ connection lost, reconnecting...")
		if err := p.connect(); err != nil {
			return fmt.Errorf("reconnect: %w", err)
		}
	}

	err = p.ch.PublishWithContext(ctx, p.cfg.Exchange, msg.Topic(), false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    msg.ID,
		Timestamp:    msg.CreatedAt,
		Body:         payload,
	})
	if err != nil {
		return fmt.Errorf("publish to exchange %q: %w", p.cfg.Exchange, err)
	}

	log.Printf("published %s with routing key %q", msg.ID, msg.Topic())
	return nil
}

// Close closes the channel and the connection.
func (p *Publisher) Close() error {
	if p.ch != nil {
		_ = p.ch.Close()
	}
	if p.conn != nil {
		return p.conn.Close()
	}
	return nil
}
