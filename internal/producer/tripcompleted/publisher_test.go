package tripcompleted_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace/noop"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	"github.com/fumoid/x-course-avito/internal/producer/tripcompleted"
)

type fakeProducer struct {
	recs []*kgo.Record
	err  error
}

func (f *fakeProducer) ProduceSync(_ context.Context, rs ...*kgo.Record) kgo.ProduceResults {
	f.recs = append(f.recs, rs...)
	if f.err != nil {
		return kgo.ProduceResults{{Err: f.err}}
	}
	out := make(kgo.ProduceResults, 0, len(rs))
	for _, rec := range rs {
		out = append(out, kgo.ProduceResult{Record: rec})
	}
	return out
}

type stubIDs struct{ id uuid.UUID }

func (s stubIDs) New() uuid.UUID { return s.id }

type stubClock struct{ t time.Time }

func (s stubClock) Now() time.Time { return s.t }

type stubMetrics struct {
	event  string
	result string
}

func (m *stubMetrics) PublishDuration(context.Context, float64, string) {}

func (m *stubMetrics) EventPublished(_ context.Context, eventType, result string) {
	m.event = eventType
	m.result = result
}

type stubLog struct{ msg string }

func (s *stubLog) ErrorContext(_ context.Context, msg string, _ ...any) { s.msg = msg }

func sampleTrip() domain.Trip {
	started := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	finished := started.Add(18 * time.Minute)
	return domain.Trip{
		ID:         uuid.MustParse("1f0a9c62-4a1c-4f2e-9d33-2a4bb0f0b111"),
		UserID:     uuid.MustParse("5cb72c04-7650-45c9-a79b-bcdba0631e0c"),
		DriverID:   uuid.MustParse("8860b315-ec86-42eb-a17c-7c163d721ff5"),
		Price:      1450,
		Status:     domain.StatusCompleted,
		StartedAt:  started,
		FinishedAt: &finished,
	}
}

func TestPublisherSuccess(t *testing.T) {
	t.Parallel()
	prod := &fakeProducer{}
	metrics := &stubMetrics{}
	eventID := uuid.MustParse("9f1d2c8e-4b3a-4c1f-8e2d-77c0b5a1e934")
	occurred := time.Date(2026, 8, 24, 12, 18, 0, 0, time.UTC)
	pub := tripcompleted.New(
		prod,
		"trip.events.v1",
		time.Second,
		metrics,
		&stubLog{},
		noop.NewTracerProvider().Tracer("test"),
		stubIDs{id: eventID},
		stubClock{t: occurred},
	)
	trip := sampleTrip()
	if err := pub.TripCompleted(context.Background(), trip); err != nil {
		t.Fatal(err)
	}
	if len(prod.recs) != 1 {
		t.Fatalf("recs = %d", len(prod.recs))
	}
	rec := prod.recs[0]
	if rec.Topic != "trip.events.v1" {
		t.Fatalf("topic = %s", rec.Topic)
	}
	if string(rec.Key) != trip.ID.String() {
		t.Fatalf("key = %s", rec.Key)
	}
	headers := map[string]string{}
	for _, h := range rec.Headers {
		headers[h.Key] = string(h.Value)
	}
	if headers["event_type"] != tripcompleted.EventType {
		t.Fatalf("event_type = %s", headers["event_type"])
	}
	if headers["event_id"] != eventID.String() {
		t.Fatalf("event_id = %s", headers["event_id"])
	}
	if headers["content-type"] != "application/json" {
		t.Fatalf("content-type = %s", headers["content-type"])
	}
	var body tripcompleted.Event
	if err := json.Unmarshal(rec.Value, &body); err != nil {
		t.Fatal(err)
	}
	if body.EventID != eventID.String() || body.EventType != tripcompleted.EventType || body.TripID != trip.ID.String() {
		t.Fatalf("body = %+v", body)
	}
	if body.Price != 1450 || body.FinishedAt != "2026-08-24T12:18:00Z" {
		t.Fatalf("body times/price = %+v", body)
	}
	if metrics.result != "ok" || metrics.event != tripcompleted.EventType {
		t.Fatalf("metrics = %+v", metrics)
	}
}

func TestPublisherError(t *testing.T) {
	t.Parallel()
	prod := &fakeProducer{err: errors.New("broker down")}
	metrics := &stubMetrics{}
	log := &stubLog{}
	pub := tripcompleted.New(
		prod,
		"trip.events.v1",
		time.Second,
		metrics,
		log,
		noop.NewTracerProvider().Tracer("test"),
		stubIDs{id: uuid.New()},
		stubClock{t: time.Now().UTC()},
	)
	err := pub.TripCompleted(context.Background(), sampleTrip())
	if err == nil {
		t.Fatal("expected error")
	}
	if metrics.result != "error" {
		t.Fatalf("result = %s", metrics.result)
	}
	if log.msg == "" {
		t.Fatal("expected error log")
	}
}
