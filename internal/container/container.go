package container

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fumoid/x-course-avito/internal/config"
	"github.com/fumoid/x-course-avito/internal/consumer/tripcommands"
	"github.com/fumoid/x-course-avito/internal/gateway/push"
	grpcserver "github.com/fumoid/x-course-avito/internal/grpc"
	creategrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/create"
	finishgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/finish"
	getgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/get"
	createposgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/create"
	listposgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/position/list"
	watchgrpc "github.com/fumoid/x-course-avito/internal/grpc/trip/watch"
	httpapi "github.com/fumoid/x-course-avito/internal/http"
	"github.com/fumoid/x-course-avito/internal/http/health"
	createhttp "github.com/fumoid/x-course-avito/internal/http/trip/create"
	finishhttp "github.com/fumoid/x-course-avito/internal/http/trip/finish"
	gethttp "github.com/fumoid/x-course-avito/internal/http/trip/get"
	createposhttp "github.com/fumoid/x-course-avito/internal/http/trip/position/create"
	listposhttp "github.com/fumoid/x-course-avito/internal/http/trip/position/list"
	kafkax "github.com/fumoid/x-course-avito/internal/infra/kafka"
	"github.com/fumoid/x-course-avito/internal/infra/postgres"
	"github.com/fumoid/x-course-avito/internal/infra/postgres/transaction"
	"github.com/fumoid/x-course-avito/internal/infra/telemetry"
	"github.com/fumoid/x-course-avito/internal/producer/tripcompleted"
	realtime "github.com/fumoid/x-course-avito/internal/realtime/positions"
	triprepo "github.com/fumoid/x-course-avito/internal/repository/trip"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
	finishuc "github.com/fumoid/x-course-avito/internal/usecase/trip/finish"
	getuc "github.com/fumoid/x-course-avito/internal/usecase/trip/get"
	createposuc "github.com/fumoid/x-course-avito/internal/usecase/trip/position/create"
	listposuc "github.com/fumoid/x-course-avito/internal/usecase/trip/position/list"
	"github.com/fumoid/x-course-avito/internal/worker/positions"
)

type Container struct {
	Config         config.Config
	Logger         *slog.Logger
	Pool           *pgxpool.Pool
	Server         *http.Server
	GRPC           *grpcserver.Server
	Positions      *positions.Pool
	PushClient     *push.Client
	Kafka          *kafkax.Client
	Hub            *realtime.Hub
	telemetry      *telemetry.Provider
	consumerCancel context.CancelFunc
	consumerDone   chan struct{}
}

func New(ctx context.Context, cfg config.Config) (*Container, error) {
	tel, err := telemetry.New(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("init telemetry: %w", err)
	}

	tracer := postgres.NewQueryTracer(tel.Tracer, tel.DBDuration)
	pool, err := postgres.NewPool(ctx, cfg, tracer)
	if err != nil {
		_ = tel.Shutdown(ctx)
		return nil, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.DatabaseConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}

	repo := triprepo.New(pool, cfg.DatabaseQueryTimeout)
	if err := tel.RegisterActiveTrips(repo.CountActive); err != nil {
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, err
	}

	txm := transaction.NewManager(pool, cfg.DatabaseQueryTimeout)
	clock := systemClock{}
	ids := uuidGenerator{}
	hub := realtime.NewHub(cfg.WatchBufferSize)

	pushClient, err := push.New(cfg.PushGRPCAddr, cfg.PushRequestTimeout, tel.Logger, tel.RPCMetrics)
	if err != nil {
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, err
	}

	positionPool := positions.New(
		positions.Config{
			CheckInterval: cfg.PositionCheckInterval,
			StaleAfter:    cfg.PositionStaleAfter,
			Workers:       cfg.PositionWorkers,
			QueueSize:     cfg.PositionQueueSize,
			ScanBatchSize: cfg.PositionScanBatchSize,
			PushTimeout:   cfg.PushRequestTimeout,
		},
		repo,
		pushClient,
		positions.NewTicker(cfg.PositionCheckInterval),
		tel.WorkerMetrics,
		tel.Logger,
		tel.Tracer,
	)
	if err := tel.RegisterPositionPool(positionPool.QueueSize, positionPool.ActiveWorkers); err != nil {
		_ = pushClient.Close()
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, err
	}

	kafkaClient, err := kafkax.New(cfg.BrokerBrokers, cfg.ConsumerGroup, cfg.TripCommandsTopic)
	if err != nil {
		_ = pushClient.Close()
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, err
	}
	if err := tel.RegisterConsumerLag(kafkaClient.Lag); err != nil {
		kafkaClient.Close()
		_ = pushClient.Close()
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, err
	}

	publisher := tripcompleted.New(
		kafkaClient.Inner(),
		cfg.TripEventsTopic,
		cfg.KafkaProduceTimeout,
		tel.BusMetrics,
		tel.Logger,
		tel.Tracer,
		ids,
		clock,
	)

	createUseCase := createuc.New(repo, txm, clock, ids, tel.Logger, tel.TripMetrics, cfg.IdempotencyTTL)
	getUseCase := getuc.New(repo)
	finishUseCase := tripcompleted.Wrap(finishuc.New(repo, txm, clock, tel.Logger, tel.TripMetrics), publisher, hub)
	createPosUseCase := realtime.NewFanout(createposuc.New(repo, txm, clock, positionPool, tel.Logger, tel.PositionSaved), hub)
	listPosUseCase := listposuc.New(repo)

	httpServer := httpapi.New(
		createhttp.New(createUseCase, tel.Logger),
		gethttp.New(getUseCase, tel.Logger),
		finishhttp.New(finishUseCase, tel.Logger),
		createposhttp.New(createPosUseCase, tel.Logger),
		listposhttp.New(listPosUseCase, tel.Logger),
		health.New(pool, cfg.DatabaseQueryTimeout),
	)
	handler := httpapi.NewRouter(httpServer, tel.Logger, tel.ActiveRequests)
	httpSrv := httpapi.NewHTTPServer(
		cfg.HTTPAddr,
		handler,
		cfg.HTTPReadTimeout,
		cfg.HTTPReadHeaderTimeout,
		cfg.HTTPWriteTimeout,
		cfg.HTTPIdleTimeout,
	)

	grpcSrv := grpcserver.New(
		creategrpc.New(createUseCase),
		getgrpc.New(getUseCase),
		finishgrpc.New(finishUseCase),
		createposgrpc.New(createPosUseCase),
		listposgrpc.New(listPosUseCase),
		watchgrpc.New(getUseCase, hub),
		tel.Logger,
		tel.RPCMetrics,
	)
	if err := grpcSrv.Listen(cfg.GRPCAddr); err != nil {
		kafkaClient.Close()
		_ = pushClient.Close()
		pool.Close()
		_ = tel.Shutdown(ctx)
		return nil, err
	}

	commandHandler := tripcommands.NewHandler(createUseCase, txm, repo, tel.BusMetrics)
	consumer := tripcommands.NewConsumer(
		kafkaClient.Inner(),
		commandHandler,
		tel.BusMetrics,
		tel.Logger,
		tel.Tracer,
		cfg.TripCommandsTopic,
		cfg.ConsumerGroup,
		cfg.TripCommandsDLQTopic,
		cfg.KafkaProduceTimeout,
	)
	consumerCtx, consumerCancel := context.WithCancel(context.Background())
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		_ = consumer.Run(consumerCtx)
	}()

	positionPool.Start()

	return &Container{
		Config:         cfg,
		Logger:         tel.Logger,
		Pool:           pool,
		Server:         httpSrv,
		GRPC:           grpcSrv,
		Positions:      positionPool,
		PushClient:     pushClient,
		Kafka:          kafkaClient,
		Hub:            hub,
		telemetry:      tel,
		consumerCancel: consumerCancel,
		consumerDone:   consumerDone,
	}, nil
}

func (c *Container) Close(ctx context.Context) error {
	var first error
	if c.Hub != nil {
		c.Hub.Close()
	}
	if c.GRPC != nil {
		c.GRPC.GracefulStop(ctx)
	}
	if c.consumerCancel != nil {
		c.consumerCancel()
	}
	if c.consumerDone != nil {
		select {
		case <-c.consumerDone:
		case <-ctx.Done():
			if first == nil {
				first = fmt.Errorf("consumer shutdown: %w", ctx.Err())
			}
		}
	}
	if c.Positions != nil {
		if err := c.Positions.Stop(ctx); err != nil && first == nil {
			first = err
		}
	}
	if c.PushClient != nil {
		if err := c.PushClient.Close(); err != nil && first == nil {
			first = err
		}
	}
	if c.Kafka != nil {
		c.Kafka.Close()
	}
	if err := postgres.ClosePool(ctx, c.Pool); err != nil && first == nil {
		first = err
	}
	if c.telemetry != nil {
		if err := c.telemetry.Shutdown(ctx); err != nil && first == nil {
			first = err
		}
	}
	return first
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

type uuidGenerator struct{}

func (uuidGenerator) New() uuid.UUID {
	return uuid.New()
}
