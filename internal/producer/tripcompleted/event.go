package tripcompleted

import (
	"time"

	"github.com/google/uuid"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
)

const EventType = "trip.completed"

type Event struct {
	EventID    string `json:"event_id"`
	EventType  string `json:"event_type"`
	TripID     string `json:"trip_id"`
	UserID     string `json:"user_id"`
	DriverID   string `json:"driver_id"`
	Price      int64  `json:"price"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	OccurredAt string `json:"occurred_at"`
}

func NewEvent(trip domain.Trip, eventID uuid.UUID, occurredAt time.Time) Event {
	finishedAt := occurredAt
	if trip.FinishedAt != nil {
		finishedAt = *trip.FinishedAt
	}
	return Event{
		EventID:    eventID.String(),
		EventType:  EventType,
		TripID:     trip.ID.String(),
		UserID:     trip.UserID.String(),
		DriverID:   trip.DriverID.String(),
		Price:      trip.Price,
		StartedAt:  formatTime(trip.StartedAt),
		FinishedAt: formatTime(finishedAt),
		OccurredAt: formatTime(occurredAt),
	}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
