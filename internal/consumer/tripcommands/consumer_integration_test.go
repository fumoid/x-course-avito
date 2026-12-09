//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/fumoid/x-course-avito/internal/consumer/tripcommands"
	"github.com/fumoid/x-course-avito/internal/infra/postgres/transaction"
	triprepo "github.com/fumoid/x-course-avito/internal/repository/trip"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
)

type nopLog struct{}

func (nopLog) InfoContext(context.Context, string, ...any)  {}
func (nopLog) ErrorContext(context.Context, string, ...any) {}

type nopMetrics struct{}

func (nopMetrics) CommandConsumed(context.Context, string) {}
func (nopMetrics) TripCreated(context.Context)             {}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

type ids struct{}

func (ids) New() uuid.UUID { return uuid.New() }

func TestCommandFromTopicCreatesTrip(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	brokers := strings.Split(os.Getenv("BROKER_BROKERS"), ",")
	if dsn == "" || os.Getenv("BROKER_BROKERS") == "" {
		t.Skip("DATABASE_URL and BROKER_BROKERS are required")
	}
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	repo := triprepo.New(pool, 3*time.Second)
	txm := transaction.NewManager(pool, 3*time.Second)
	create := createuc.New(repo, txm, systemClock{}, ids{}, nopLog{}, nopMetrics{}, time.Hour)
	handler := tripcommands.NewHandler(create, txm, repo, nopMetrics{})

	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup("trip-service-itest-"+uuid.NewString()),
		kgo.ConsumeTopics("trip.commands.v1"),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	consumer := tripcommands.NewConsumer(
		client,
		handler,
		nopMetrics{},
		nopLog{},
		noop.NewTracerProvider().Tracer("test"),
		"trip.commands.v1",
		"trip-service",
		"trip.commands.v1.dlq",
		5*time.Second,
	)
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = consumer.Run(runCtx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})

	commandID := uuid.New()
	driverID := uuid.New()
	payload, _ := json.Marshal(map[string]any{
		"command_id": commandID.String(),
		"user_id":    uuid.NewString(),
		"driver_id":  driverID.String(),
		"start_point": map[string]any{
			"latitude":  59.9398,
			"longitude": 30.3146,
		},
		"end_point": map[string]any{
			"latitude":  59.9290,
			"longitude": 30.3626,
		},
		"price":     1450,
		"issued_at": "2026-08-24T12:00:00Z",
	})
	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(producer.Close)
	if err := producer.ProduceSync(ctx, &kgo.Record{
		Topic: "trip.commands.v1",
		Key:   []byte(driverID.String()),
		Value: payload,
	}).FirstErr(); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for {
		found, err := repo.FindProcessedCommand(ctx, commandID)
		if err != nil {
			t.Fatal(err)
		}
		if found != nil {
			trip, err := repo.Get(ctx, *found)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, _ = pool.Exec(context.Background(), "DELETE FROM processed_commands WHERE command_id = $1", commandID)
				_, _ = pool.Exec(context.Background(), "DELETE FROM trips WHERE id = $1", trip.ID)
			})
			if trip.DriverID != driverID {
				t.Fatalf("driver = %s", trip.DriverID)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("trip was not created from command")
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}
