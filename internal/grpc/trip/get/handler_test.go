package get_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	getgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/get"
)

type stubUC struct {
	trip domain.Trip
	err  error
}

func (s stubUC) Execute(_ context.Context, _ uuid.UUID) (domain.Trip, error) {
	return s.trip, s.err
}

func TestGetTripSuccess(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	h := getgrpc.New(stubUC{trip: domain.Trip{ID: id, Status: domain.StatusActive}})
	got, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: id.String()})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetId() != id.String() {
		t.Fatalf("id = %s", got.GetId())
	}
}

func TestGetTripErrors(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	cases := []struct {
		name string
		uc   stubUC
		req  *tripv1.GetTripRequest
		code codes.Code
	}{
		{"invalid", stubUC{}, &tripv1.GetTripRequest{TripId: "bad"}, codes.InvalidArgument},
		{"not found", stubUC{err: domain.ErrTripNotFound}, &tripv1.GetTripRequest{TripId: id.String()}, codes.NotFound},
		{"internal", stubUC{err: errBoom}, &tripv1.GetTripRequest{TripId: id.String()}, codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := getgrpc.New(tc.uc).GetTrip(context.Background(), tc.req)
			if status.Code(err) != tc.code {
				t.Fatalf("code = %s want %s", status.Code(err), tc.code)
			}
		})
	}
}

type errBoomT string

func (e errBoomT) Error() string { return string(e) }

var errBoom = errBoomT("sql: boom")
