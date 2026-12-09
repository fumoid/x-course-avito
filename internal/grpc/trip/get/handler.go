package get

import (
	"context"

	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	"github.com/fumoid/x-course-avito/internal/grpc/convert"
	"github.com/fumoid/x-course-avito/internal/grpc/domainerror"
)

type Handler struct {
	uc useCase
}

func New(uc useCase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	id, err := convert.UUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, domainerror.Map(err)
	}
	entity, err := h.uc.Execute(ctx, id)
	if err != nil {
		return nil, domainerror.Map(err)
	}
	return convert.Trip(entity), nil
}
