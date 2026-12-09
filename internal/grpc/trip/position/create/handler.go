package create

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

func (h *Handler) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	cmd, err := convert.AddPositionCommand(req)
	if err != nil {
		return nil, domainerror.Map(err)
	}
	position, err := h.uc.Execute(ctx, cmd)
	if err != nil {
		return nil, domainerror.Map(err)
	}
	return convert.Position(position), nil
}
