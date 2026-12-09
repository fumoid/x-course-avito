package watch_test

import (
	"context"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/goleak"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	watchgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/watch"
	realtime "github.com/fumoid/x-course-avito/internal/realtime/positions"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type stubGet struct {
	trip domain.Trip
	err  error
}

func (s stubGet) Execute(context.Context, uuid.UUID) (domain.Trip, error) {
	return s.trip, s.err
}

func startWatch(t *testing.T, get stubGet, hub *realtime.Hub) tripv1.TripServiceClient {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	tripv1.RegisterTripServiceServer(srv, &watchServer{h: watchgrpc.New(get, hub)})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})
	conn, err := grpc.NewClient("passthrough://bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return tripv1.NewTripServiceClient(conn)
}

type watchServer struct {
	tripv1.UnimplementedTripServiceServer
	h *watchgrpc.Handler
}

func (s *watchServer) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	return s.h.WatchTripPositions(req, stream)
}

func waitSubscribed(t *testing.T, hub *realtime.Hub, tripID uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for hub.Count(tripID) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("subscriber did not appear")
		}
		runtime.Gosched()
	}
}

func TestWatchReceivesPositions(t *testing.T) {
	hub := realtime.NewHub(4)
	tripID := uuid.New()
	client := startWatch(t, stubGet{trip: domain.Trip{ID: tripID, Status: domain.StatusActive}}, hub)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stream, err := client.WatchTripPositions(ctx, &tripv1.WatchTripPositionsRequest{TripId: tripID.String()})
	if err != nil {
		t.Fatal(err)
	}
	waitSubscribed(t, hub, tripID)
	hub.Publish(domain.Position{ID: 1, TripID: tripID, Latitude: 1, Longitude: 2})
	got, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if got.GetId() != 1 {
		t.Fatalf("id = %d", got.GetId())
	}
	cancel()
	_, err = stream.Recv()
	if err == nil {
		t.Fatal("expected stream close")
	}
}

func TestWatchClosesOnFinish(t *testing.T) {
	hub := realtime.NewHub(4)
	tripID := uuid.New()
	client := startWatch(t, stubGet{trip: domain.Trip{ID: tripID, Status: domain.StatusActive}}, hub)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stream, err := client.WatchTripPositions(ctx, &tripv1.WatchTripPositionsRequest{TripId: tripID.String()})
	if err != nil {
		t.Fatal(err)
	}
	waitSubscribed(t, hub, tripID)
	hub.CloseTrip(tripID)
	_, err = stream.Recv()
	if err != io.EOF && status.Code(err) != codes.OK {
		t.Fatalf("got %v", err)
	}
}

func TestWatchCompletedTrip(t *testing.T) {
	hub := realtime.NewHub(4)
	tripID := uuid.New()
	client := startWatch(t, stubGet{trip: domain.Trip{ID: tripID, Status: domain.StatusCompleted}}, hub)
	stream, err := client.WatchTripPositions(context.Background(), &tripv1.WatchTripPositionsRequest{TripId: tripID.String()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = stream.Recv()
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %s", status.Code(err))
	}
}

func TestWatchNotFound(t *testing.T) {
	hub := realtime.NewHub(4)
	client := startWatch(t, stubGet{err: domain.ErrTripNotFound}, hub)
	stream, err := client.WatchTripPositions(context.Background(), &tripv1.WatchTripPositionsRequest{TripId: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = stream.Recv()
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %s", status.Code(err))
	}
}

func TestWatchSlowClient(t *testing.T) {
	hub := realtime.NewHub(1)
	tripID := uuid.New()
	client := startWatch(t, stubGet{trip: domain.Trip{ID: tripID, Status: domain.StatusActive}}, hub)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stream, err := client.WatchTripPositions(ctx, &tripv1.WatchTripPositionsRequest{TripId: tripID.String()})
	if err != nil {
		t.Fatal(err)
	}
	waitSubscribed(t, hub, tripID)
	deadline := time.Now().Add(2 * time.Second)
	for n := int64(1); hub.Count(tripID) > 0; n++ {
		if time.Now().After(deadline) {
			t.Fatal("slow subscriber was not dropped")
		}
		hub.Publish(domain.Position{ID: n, TripID: tripID})
	}
	var got error
	for {
		_, got = stream.Recv()
		if got != nil {
			break
		}
	}
	if status.Code(got) != codes.ResourceExhausted {
		t.Fatalf("got %v", got)
	}
}
