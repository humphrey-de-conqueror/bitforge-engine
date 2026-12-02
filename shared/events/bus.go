package events

import (
	"context"
	"time"
)

// DomainEvent is the immutable envelope published across domain boundaries (§2.5).
type DomainEvent struct {
	ID          string    `json:"id"`
	Topic       string    `json:"topic"`
	AggregateID string    `json:"aggregate_id"`
	OccurredAt  time.Time `json:"occurred_at"`
	Payload     any       `json:"payload"`
}

// Handler processes a published domain event asynchronously.
type Handler func(ctx context.Context, event DomainEvent) error

// Publisher emits domain events without knowing subscribers (§2.5).
type Publisher interface {
	Publish(ctx context.Context, event DomainEvent) error
}

// Subscriber registers event listeners (in-process channels in local mode, NATS in network mode).
type Subscriber interface {
	Subscribe(topic string, handler Handler) (unsubscribe func(), err error)
}

// Bus combines publishing and subscribing.
type Bus interface {
	Publisher
	Subscriber
}