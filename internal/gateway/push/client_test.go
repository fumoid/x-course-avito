package push_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/fumoid/x-course-avito/internal/gateway/push"
	pushv1 "github.com/fumoid/x-course-avito/internal/generated/push/v1"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type fakeAPI struct {
	req *pushv1.SendPushRequest
	err error
}

func (f *fakeAPI) SendPush(_ context.Context, in *pushv1.SendPushRequest, _ ...grpc.CallOption) (*pushv1.SendPushResponse, error) {
	f.req = in
	if f.err != nil {
		return nil, f.err
	}
	return &pushv1.SendPushResponse{MessageId: "msg-1"}, nil
}

func TestRequestPositionSuccess(t *testing.T) {
	t.Parallel()
	tripID := uuid.New()
	driverID := uuid.New()
	api := &fakeAPI{}
	client := push.NewWithAPI(api, time.Second, testLogger())

	if err := client.RequestPosition(context.Background(), tripID, driverID); err != nil {
		t.Fatal(err)
	}
	if api.req.GetKind() != pushv1.PushKind_PUSH_KIND_REQUEST_POSITION {
		t.Fatalf("kind = %v", api.req.GetKind())
	}
	if api.req.GetRecipientId() != driverID.String() {
		t.Fatalf("recipient = %s", api.req.GetRecipientId())
	}
	if api.req.GetData()["trip_id"] != tripID.String() {
		t.Fatalf("data = %v", api.req.GetData())
	}
}

func TestRequestPositionUnavailable(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{err: status.Error(codes.Unavailable, "down")}
	client := push.NewWithAPI(api, time.Second, testLogger())
	err := client.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("got %v", err)
	}
}

func TestRequestPositionDeadlineExceeded(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{err: status.Error(codes.DeadlineExceeded, "slow")}
	client := push.NewWithAPI(api, time.Second, testLogger())
	err := client.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("got %v", err)
	}
}

func TestRequestPositionResourceExhausted(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{err: status.Error(codes.ResourceExhausted, "limit")}
	client := push.NewWithAPI(api, time.Second, testLogger())
	err := client.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("got %v", err)
	}
}

func TestRequestPositionOtherError(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{err: errors.New("boom")}
	client := push.NewWithAPI(api, time.Second, testLogger())
	if err := client.RequestPosition(context.Background(), uuid.New(), uuid.New()); err == nil {
		t.Fatal("expected error")
	}
}
