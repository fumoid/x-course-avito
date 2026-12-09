package grpcserver

import (
	"context"
	"fmt"
	"log/slog"
	"net"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	"github.com/fumoid/x-course-avito/internal/grpc/interceptor"
	creategrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/create"
	finishgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/finish"
	getgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/get"
	createposgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/create"
	listposgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/list"
	watchgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/watch"
)

type rpcMetrics interface {
	ServerDuration(ctx context.Context, seconds float64, method, status string)
	ClientDuration(ctx context.Context, seconds float64, method, status string)
}

type Server struct {
	tripv1.UnimplementedTripServiceServer
	create    *creategrpc.Handler
	get       *getgrpc.Handler
	finish    *finishgrpc.Handler
	createPos *createposgrpc.Handler
	listPos   *listposgrpc.Handler
	watch     *watchgrpc.Handler
	grpc      *grpc.Server
	health    *health.Server
	listener  net.Listener
}

func New(
	createHandler *creategrpc.Handler,
	getHandler *getgrpc.Handler,
	finishHandler *finishgrpc.Handler,
	createPosHandler *createposgrpc.Handler,
	listPosHandler *listposgrpc.Handler,
	watchHandler *watchgrpc.Handler,
	log *slog.Logger,
	metrics rpcMetrics,
) *Server {
	healthServer := health.NewServer()
	grpcServer := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(
			interceptor.UnaryRecover(log),
			interceptor.UnaryLogging(log),
			interceptor.UnaryMetrics(metrics),
		),
		grpc.ChainStreamInterceptor(
			interceptor.StreamRecover(log),
			interceptor.StreamLogging(log),
			interceptor.StreamMetrics(metrics),
		),
	)
	server := &Server{
		create:    createHandler,
		get:       getHandler,
		finish:    finishHandler,
		createPos: createPosHandler,
		listPos:   listPosHandler,
		watch:     watchHandler,
		grpc:      grpcServer,
		health:    healthServer,
	}
	tripv1.RegisterTripServiceServer(grpcServer, server)
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	reflection.Register(grpcServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	return server
}

func (s *Server) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.create.CreateTrip(ctx, req)
}

func (s *Server) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.get.GetTrip(ctx, req)
}

func (s *Server) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finish.FinishTrip(ctx, req)
}

func (s *Server) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return s.createPos.AddPosition(ctx, req)
}

func (s *Server) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return s.listPos.ListPositions(ctx, req)
}

func (s *Server) WatchTripPositions(req *tripv1.WatchTripPositionsRequest, stream tripv1.TripService_WatchTripPositionsServer) error {
	return s.watch.WatchTripPositions(req, stream)
}

func (s *Server) Listen(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen grpc %s: %w", addr, err)
	}
	s.listener = listener
	return nil
}

func (s *Server) Serve() error {
	if s.listener == nil {
		return fmt.Errorf("grpc listener is not initialized")
	}
	return s.grpc.Serve(s.listener)
}

func (s *Server) Addr() string {
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func (s *Server) GracefulStop(ctx context.Context) {
	s.health.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	done := make(chan struct{})
	go func() {
		s.grpc.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		s.grpc.Stop()
		<-done
	}
}
