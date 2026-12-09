package tripcommands

import (
	"context"
	"fmt"

	triprepo "github.com/fumoid/x-course-avito/internal/repository/trip"
)

const (
	resultOK        = "ok"
	resultDuplicate = "duplicate"
	resultDLQ       = "dlq"
)

type Handler struct {
	create  tripCreator
	tx      txManager
	store   commandStore
	metrics busMetrics
}

func NewHandler(create tripCreator, tx txManager, store commandStore, metrics busMetrics) *Handler {
	return &Handler{create: create, tx: tx, store: store, metrics: metrics}
}

func (h *Handler) Handle(ctx context.Context, payload []byte) error {
	cmd, err := ParseCommand(payload)
	if err != nil {
		return err
	}

	duplicate := false
	err = h.tx.Do(ctx, func(ctx context.Context) error {
		if err := h.store.LockCommand(ctx, cmd.CommandID); err != nil {
			return err
		}
		existing, err := h.store.FindProcessedCommand(ctx, cmd.CommandID)
		if err != nil {
			return err
		}
		if existing != nil {
			duplicate = true
			return nil
		}
		result, err := h.create.Execute(ctx, cmd.Create)
		if err != nil {
			return err
		}
		if err := h.store.SaveProcessedCommand(ctx, cmd.CommandID, result.Trip.ID); err != nil {
			if triprepo.IsProcessedCommandExists(err) {
				duplicate = true
				return nil
			}
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("handle create trip command: %w", err)
	}
	if duplicate {
		h.record(ctx, resultDuplicate)
		return nil
	}
	h.record(ctx, resultOK)
	return nil
}

func (h *Handler) record(ctx context.Context, result string) {
	if h.metrics != nil {
		h.metrics.CommandConsumed(ctx, result)
	}
}
