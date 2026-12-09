package watch

import (
	"context"

	"github.com/google/uuid"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	realtime "github.com/fumoid/x-course-avito/internal/realtime/positions"
)

type (
	useCase interface {
		Execute(ctx context.Context, id uuid.UUID) (domain.Trip, error)
	}

	hub interface {
		Subscribe(tripID uuid.UUID) *realtime.Sub
		Unsubscribe(sub *realtime.Sub)
	}
)
