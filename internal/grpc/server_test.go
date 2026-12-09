package grpcserver_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	reflectionpb "google.golang.org/grpc/reflection/grpc_reflection_v1"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	grpcserver "github.com/fumoid/x-course-avito/internal/grpc"
	creategrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/create"
	finishgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/finish"
	getgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/get"
	createposgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/create"
	listposgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/list"
	watchgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/watch"
	realtime "github.com/fumoid/x-course-avito/internal/realtime/positions"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
	createposuc "github.com/fumoid/x-course-avito/internal/usecase/trip/position/create"
)

type nopMetrics struct{}

func (nopMetrics) ServerDuration(context.Context, float64, string, string) {}
func (nopMetrics) ClientDuration(context.Context, float64, string, string) {}

type getStub struct {
	trip domain.Trip
}

func (g getStub) Execute(_ context.Context, id uuid.UUID) (domain.Trip, error) {
	g.trip.ID = id
	return g.trip, nil
}

type createStub struct{}

func (createStub) Execute(context.Context, createuc.Command) (createuc.Result, error) {
	return createuc.Result{Trip: domain.Trip{ID: uuid.New(), Status: domain.StatusActive}}, nil
}

type posStub struct{}

func (posStub) Execute(context.Context, createposuc.Command) (domain.Position, error) {
	return domain.Position{ID: 1}, nil
}

type listStub struct{}

func (listStub) Execute(context.Context, uuid.UUID) ([]domain.Position, error) {
	return []domain.Position{}, nil
}

func startServer(t *testing.T) *grpcserver.Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	get := getStub{trip: domain.Trip{Status: domain.StatusActive}}
	srv := grpcserver.New(
		creategrpc.New(createStub{}),
		getgrpc.New(get),
		finishgrpc.New(get),
		createposgrpc.New(posStub{}),
		listposgrpc.New(listStub{}),
		watchgrpc.New(get, realtime.NewHub(4)),
		log,
		nopMetrics{},
	)
	if err := srv.Listen("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		srv.GracefulStop(ctx)
	})
	return srv
}

func TestHealthAndReflection(t *testing.T) {
	srv := startServer(t)
	conn, err := grpc.NewClient(srv.Addr(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	health := healthpb.NewHealthClient(conn)
	resp, err := health.Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("status = %s", resp.GetStatus())
	}

	ref := reflectionpb.NewServerReflectionClient(conn)
	stream, err := ref.ServerReflectionInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&reflectionpb.ServerReflectionRequest{
		MessageRequest: &reflectionpb.ServerReflectionRequest_ListServices{},
	}); err != nil {
		t.Fatal(err)
	}
	out, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	list := out.GetListServicesResponse()
	if list == nil {
		t.Fatalf("unexpected reflection response: %v", out)
	}
	var hasTrip, hasHealth, hasReflection bool
	for _, svc := range list.GetService() {
		switch svc.GetName() {
		case tripv1.TripService_ServiceDesc.ServiceName:
			hasTrip = true
		case "grpc.health.v1.Health":
			hasHealth = true
		case "grpc.reflection.v1.ServerReflection":
			hasReflection = true
		}
	}
	if !hasTrip || !hasHealth || !hasReflection {
		t.Fatalf("services trip=%v health=%v reflection=%v", hasTrip, hasHealth, hasReflection)
	}
}
