package watch

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	"github.com/fumoid/x-course-avito/internal/grpc/convert"
	"github.com/fumoid/x-course-avito/internal/grpc/domainerror"
	realtime "github.com/fumoid/x-course-avito/internal/realtime/positions"
)

type Handler struct {
	get useCase
	hub hub
}

func New(get useCase, positions hub) *Handler {
	return &Handler{get: get, hub: positions}
}

func (h *Handler) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	tripID, err := convert.UUID("trip_id", req.GetTripId())
	if err != nil {
		return domainerror.Map(err)
	}

	sub := h.hub.Subscribe(tripID)
	defer h.hub.Unsubscribe(sub)

	trip, err := h.get.Execute(stream.Context(), tripID)
	if err != nil {
		return domainerror.Map(err)
	}
	if trip.Status != domain.StatusActive {
		return domainerror.Map(domain.ErrTripCompleted)
	}

	for {
		select {
		case <-stream.Context().Done():
			return nil
		case <-sub.Done():
			return slowOrEOF(sub.Err())
		case position, ok := <-sub.C():
			if !ok {
				return slowOrEOF(sub.Err())
			}
			if err := stream.Send(convert.Position(position)); err != nil {
				return err
			}
		}
	}
}

func slowOrEOF(err error) error {
	if errors.Is(err, realtime.ErrSlowSubscriber) {
		return status.Error(codes.ResourceExhausted, "subscriber too slow")
	}
	return nil
}
