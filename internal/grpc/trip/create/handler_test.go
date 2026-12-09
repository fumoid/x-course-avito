package create_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	creategrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/create"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
)

type stubUC struct {
	result createuc.Result
	err    error
}

func (s stubUC) Execute(_ context.Context, _ createuc.Command) (createuc.Result, error) {
	return s.result, s.err
}

func validReq() *tripv1.CreateTripRequest {
	return &tripv1.CreateTripRequest{
		UserId:     uuid.NewString(),
		DriverId:   uuid.NewString(),
		StartPoint: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   &tripv1.Coordinates{Latitude: 59.8, Longitude: 30.4},
		Price:      100,
	}
}

func TestCreateTripSuccess(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	h := creategrpc.New(stubUC{result: createuc.Result{Trip: domain.Trip{ID: id, Status: domain.StatusActive}}})
	got, err := h.CreateTrip(context.Background(), validReq())
	if err != nil {
		t.Fatal(err)
	}
	if got.GetId() != id.String() {
		t.Fatalf("id = %s", got.GetId())
	}
}

func TestCreateTripErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		uc   stubUC
		req  *tripv1.CreateTripRequest
		code codes.Code
	}{
		{"invalid", stubUC{}, &tripv1.CreateTripRequest{}, codes.InvalidArgument},
		{"driver busy", stubUC{err: domain.ErrDriverBusy}, validReq(), codes.AlreadyExists},
		{"internal", stubUC{err: errBoom}, validReq(), codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := creategrpc.New(tc.uc).CreateTrip(context.Background(), tc.req)
			if status.Code(err) != tc.code {
				t.Fatalf("code = %s want %s (%v)", status.Code(err), tc.code, err)
			}
		})
	}
}

var errBoom = errString("sql: boom")

type errString string

func (e errString) Error() string { return string(e) }
