package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tripgo:tripgo@localhost:5432/tripgo?sslmode=disable")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	t.Setenv("HTTP_READ_TIMEOUT", "")
	t.Setenv("HTTP_READ_HEADER_TIMEOUT", "")
	t.Setenv("HTTP_WRITE_TIMEOUT", "")
	t.Setenv("HTTP_IDLE_TIMEOUT", "")
	t.Setenv("DATABASE_MAX_CONNS", "")
	t.Setenv("DATABASE_MIN_CONNS", "")
	t.Setenv("DATABASE_MAX_CONN_LIFETIME", "")
	t.Setenv("DATABASE_CONNECT_TIMEOUT", "")
	t.Setenv("DATABASE_QUERY_TIMEOUT", "")
	t.Setenv("IDEMPOTENCY_TTL", "")
	t.Setenv("POSITION_CHECK_INTERVAL", "")
	t.Setenv("POSITION_STALE_AFTER", "")
	t.Setenv("POSITION_WORKERS", "")
	t.Setenv("POSITION_QUEUE_SIZE", "")
	t.Setenv("POSITION_SCAN_BATCH_SIZE", "")
	t.Setenv("PUSH_HTTP_URL", "")
	t.Setenv("PUSH_GRPC_ADDR", "")
	t.Setenv("PUSH_REQUEST_TIMEOUT", "")
	t.Setenv("GRPC_ADDR", "")
	t.Setenv("BROKER_BROKERS", "")
	t.Setenv("TRIP_EVENTS_TOPIC", "")
	t.Setenv("TRIP_COMMANDS_TOPIC", "")
	t.Setenv("TRIP_COMMANDS_DLQ_TOPIC", "")
	t.Setenv("CONSUMER_GROUP", "")
	t.Setenv("WATCH_BUFFER_SIZE", "")
	t.Setenv("KAFKA_PRODUCE_TIMEOUT", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	t.Setenv("OTEL_TRACES_SAMPLER", "")
	t.Setenv(otelSemConvStabilityOptIn, "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTP_ADDR = %s", cfg.HTTPAddr)
	}
	if cfg.HTTPReadTimeout != 10*time.Second {
		t.Fatalf("HTTP_READ_TIMEOUT = %s", cfg.HTTPReadTimeout)
	}
	if cfg.IdempotencyTTL != 24*time.Hour {
		t.Fatalf("IDEMPOTENCY_TTL = %s", cfg.IdempotencyTTL)
	}
	if cfg.PositionCheckInterval != 30*time.Second {
		t.Fatalf("POSITION_CHECK_INTERVAL = %s", cfg.PositionCheckInterval)
	}
	if cfg.PositionStaleAfter != 60*time.Second {
		t.Fatalf("POSITION_STALE_AFTER = %s", cfg.PositionStaleAfter)
	}
	if cfg.PositionWorkers != 4 {
		t.Fatalf("POSITION_WORKERS = %d", cfg.PositionWorkers)
	}
	if cfg.PositionQueueSize != 100 {
		t.Fatalf("POSITION_QUEUE_SIZE = %d", cfg.PositionQueueSize)
	}
	if cfg.PositionScanBatchSize != 100 {
		t.Fatalf("POSITION_SCAN_BATCH_SIZE = %d", cfg.PositionScanBatchSize)
	}
	if cfg.PushHTTPURL != "http://localhost:8090" {
		t.Fatalf("PUSH_HTTP_URL = %s", cfg.PushHTTPURL)
	}
	if cfg.PushGRPCAddr != "localhost:8091" {
		t.Fatalf("PUSH_GRPC_ADDR = %s", cfg.PushGRPCAddr)
	}
	if cfg.GRPCAddr != ":9091" {
		t.Fatalf("GRPC_ADDR = %s", cfg.GRPCAddr)
	}
	if len(cfg.BrokerBrokers) != 1 || cfg.BrokerBrokers[0] != "localhost:19092" {
		t.Fatalf("BROKER_BROKERS = %v", cfg.BrokerBrokers)
	}
	if cfg.TripEventsTopic != "trip.events.v1" {
		t.Fatalf("TRIP_EVENTS_TOPIC = %s", cfg.TripEventsTopic)
	}
	if cfg.ConsumerGroup != "trip-service" {
		t.Fatalf("CONSUMER_GROUP = %s", cfg.ConsumerGroup)
	}
	if cfg.WatchBufferSize != 16 {
		t.Fatalf("WATCH_BUFFER_SIZE = %d", cfg.WatchBufferSize)
	}
	if cfg.PushRequestTimeout != time.Second {
		t.Fatalf("PUSH_REQUEST_TIMEOUT = %s", cfg.PushRequestTimeout)
	}
	if cfg.OTELServiceName != "trip-service" {
		t.Fatalf("OTEL_SERVICE_NAME = %s", cfg.OTELServiceName)
	}
	if cfg.OTELTracesSampler != "parentbased_always_on" {
		t.Fatalf("OTEL_TRACES_SAMPLER = %s", cfg.OTELTracesSampler)
	}
	if got := os.Getenv(otelSemConvStabilityOptIn); got != defaultOTELSemConvOptIn {
		t.Fatalf("OTEL_SEMCONV_STABILITY_OPT_IN = %q, want %q", got, defaultOTELSemConvOptIn)
	}
}

func TestLoadKeepsExistingSemConvOptIn(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tripgo:tripgo@localhost:5432/tripgo?sslmode=disable")
	t.Setenv(otelSemConvStabilityOptIn, "http")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(otelSemConvStabilityOptIn); got != "http" {
		t.Fatalf("OTEL_SEMCONV_STABILITY_OPT_IN = %q, want http", got)
	}
}

func TestLoadRejectsZeroTimeout(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tripgo:tripgo@localhost:5432/tripgo?sslmode=disable")
	t.Setenv(otelSemConvStabilityOptIn, "")
	t.Setenv("HTTP_READ_TIMEOUT", "0s")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for zero timeout")
	}
}

func TestLoadRejectsZeroWorkers(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tripgo:tripgo@localhost:5432/tripgo?sslmode=disable")
	t.Setenv(otelSemConvStabilityOptIn, "")
	t.Setenv("POSITION_WORKERS", "0")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for zero workers")
	}
}

func TestLoadRejectsMinGreaterThanMax(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://tripgo:tripgo@localhost:5432/tripgo?sslmode=disable")
	t.Setenv(otelSemConvStabilityOptIn, "")
	t.Setenv("DATABASE_MAX_CONNS", "2")
	t.Setenv("DATABASE_MIN_CONNS", "5")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for min > max")
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing DATABASE_URL")
	}
}
