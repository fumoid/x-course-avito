package tripcompleted

import (
	"context"

	"github.com/google/uuid"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
)

type (
	finisher interface {
		Execute(ctx context.Context, id uuid.UUID) (domain.Trip, error)
	}

	tripCloser interface {
		CloseTrip(tripID uuid.UUID)
	}

	eventPublisher interface {
		TripCompleted(ctx context.Context, trip domain.Trip) error
	}
)

type Hook struct {
	inner     finisher
	publisher eventPublisher
	hub       tripCloser
}

func Wrap(inner finisher, publisher eventPublisher, hub tripCloser) *Hook {
	return &Hook{inner: inner, publisher: publisher, hub: hub}
}

func (h *Hook) Execute(ctx context.Context, id uuid.UUID) (domain.Trip, error) {
	trip, err := h.inner.Execute(ctx, id)
	if err != nil {
		return domain.Trip{}, err
	}
	if h.hub != nil {
		h.hub.CloseTrip(id)
	}
	if h.publisher != nil {
		_ = h.publisher.TripCompleted(ctx, trip)
	}
	return trip, nil
}
