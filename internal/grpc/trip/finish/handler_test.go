package finish_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	finishgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/finish"
)

type stubUC struct {
	trip domain.Trip
	err  error
}

func (s stubUC) Execute(_ context.Context, _ uuid.UUID) (domain.Trip, error) {
	return s.trip, s.err
}

func TestFinishTripSuccess(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	done := time.Now().UTC()
	h := finishgrpc.New(stubUC{trip: domain.Trip{ID: id, Status: domain.StatusCompleted, FinishedAt: &done}})
	got, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: id.String()})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Fatalf("status = %v", got.GetStatus())
	}
}

func TestFinishTripErrors(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	cases := []struct {
		name string
		uc   stubUC
		req  *tripv1.FinishTripRequest
		code codes.Code
	}{
		{"invalid", stubUC{}, &tripv1.FinishTripRequest{}, codes.InvalidArgument},
		{"not found", stubUC{err: domain.ErrTripNotFound}, &tripv1.FinishTripRequest{TripId: id.String()}, codes.NotFound},
		{"completed", stubUC{err: domain.ErrTripCompleted}, &tripv1.FinishTripRequest{TripId: id.String()}, codes.FailedPrecondition},
		{"internal", stubUC{err: errBoom}, &tripv1.FinishTripRequest{TripId: id.String()}, codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := finishgrpc.New(tc.uc).FinishTrip(context.Background(), tc.req)
			if status.Code(err) != tc.code {
				t.Fatalf("code = %s want %s", status.Code(err), tc.code)
			}
		})
	}
}

type errBoomT string

func (e errBoomT) Error() string { return string(e) }

var errBoom = errBoomT("sql: boom")
