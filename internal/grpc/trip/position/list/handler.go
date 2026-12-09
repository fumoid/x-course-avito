package list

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

func (h *Handler) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	tripID, err := convert.UUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, domainerror.Map(err)
	}
	items, err := h.uc.Execute(ctx, tripID)
	if err != nil {
		return nil, domainerror.Map(err)
	}
	filtered := convert.FilterPositions(items, req.GetFrom(), req.GetTo(), req.GetLimit())
	return &tripv1.ListPositionsResponse{Positions: convert.Positions(filtered)}, nil
}
