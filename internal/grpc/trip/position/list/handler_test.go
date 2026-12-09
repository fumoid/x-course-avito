package list_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	listgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/list"
)

type stubUC struct {
	items []domain.Position
	err   error
}

func (s stubUC) Execute(_ context.Context, _ uuid.UUID) ([]domain.Position, error) {
	return s.items, s.err
}

func TestListPositionsSuccess(t *testing.T) {
	t.Parallel()
	tripID := uuid.New()
	t1 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	items := []domain.Position{
		{ID: 1, TripID: tripID, RecordedAt: t1},
		{ID: 2, TripID: tripID, RecordedAt: t1.Add(time.Minute)},
	}
	h := listgrpc.New(stubUC{items: items})
	got, err := h.ListPositions(context.Background(), &tripv1.ListPositionsRequest{
		TripId: tripID.String(),
		From:   timestamppb.New(t1.Add(time.Minute)),
		Limit:  10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.GetPositions()) != 1 || got.GetPositions()[0].GetId() != 2 {
		t.Fatalf("got %+v", got.GetPositions())
	}
}

func TestListPositionsErrors(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	_, err := listgrpc.New(stubUC{}).ListPositions(context.Background(), &tripv1.ListPositionsRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s", status.Code(err))
	}
	_, err = listgrpc.New(stubUC{err: domain.ErrTripNotFound}).ListPositions(context.Background(), &tripv1.ListPositionsRequest{TripId: id.String()})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %s", status.Code(err))
	}
	_, err = listgrpc.New(stubUC{err: errBoom}).ListPositions(context.Background(), &tripv1.ListPositionsRequest{TripId: id.String()})
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %s", status.Code(err))
	}
}

type errBoomT string

func (e errBoomT) Error() string { return string(e) }

var errBoom = errBoomT("sql: boom")
