package tripcommands

import (
	"context"

	"github.com/google/uuid"

	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
)

//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

type (
	tripCreator interface {
		Execute(ctx context.Context, cmd createuc.Command) (createuc.Result, error)
	}

	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}

	commandStore interface {
		LockCommand(ctx context.Context, commandID uuid.UUID) error
		FindProcessedCommand(ctx context.Context, commandID uuid.UUID) (*uuid.UUID, error)
		SaveProcessedCommand(ctx context.Context, commandID, tripID uuid.UUID) error
	}

	busMetrics interface {
		CommandConsumed(ctx context.Context, result string)
	}

	logger interface {
		InfoContext(ctx context.Context, msg string, args ...any)
		ErrorContext(ctx context.Context, msg string, args ...any)
	}
)
