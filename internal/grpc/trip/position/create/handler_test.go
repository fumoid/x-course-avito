package create_test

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
	creategrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/create"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/position/create"
)

type stubUC struct {
	pos domain.Position
	err error
}

func (s stubUC) Execute(_ context.Context, _ createuc.Command) (domain.Position, error) {
	return s.pos, s.err
}

func validReq(tripID uuid.UUID) *tripv1.AddPositionRequest {
	return &tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		RecordedAt:  timestamppb.New(time.Date(2026, 9, 1, 10, 5, 0, 0, time.UTC)),
	}
}

func TestAddPositionSuccess(t *testing.T) {
	t.Parallel()
	tripID := uuid.New()
	h := creategrpc.New(stubUC{pos: domain.Position{ID: 3, TripID: tripID, Latitude: 59.9, Longitude: 30.3}})
	got, err := h.AddPosition(context.Background(), validReq(tripID))
	if err != nil {
		t.Fatal(err)
	}
	if got.GetId() != 3 {
		t.Fatalf("id = %d", got.GetId())
	}
}

func TestAddPositionErrors(t *testing.T) {
	t.Parallel()
	tripID := uuid.New()
	cases := []struct {
		name string
		uc   stubUC
		req  *tripv1.AddPositionRequest
		code codes.Code
	}{
		{"invalid", stubUC{}, &tripv1.AddPositionRequest{}, codes.InvalidArgument},
		{"not found", stubUC{err: domain.ErrTripNotFound}, validReq(tripID), codes.NotFound},
		{"completed", stubUC{err: domain.ErrTripCompleted}, validReq(tripID), codes.FailedPrecondition},
		{"internal", stubUC{err: errBoom}, validReq(tripID), codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := creategrpc.New(tc.uc).AddPosition(context.Background(), tc.req)
			if status.Code(err) != tc.code {
				t.Fatalf("code = %s want %s", status.Code(err), tc.code)
			}
		})
	}
}

type errBoomT string

func (e errBoomT) Error() string { return string(e) }

var errBoom = errBoomT("sql: boom")
