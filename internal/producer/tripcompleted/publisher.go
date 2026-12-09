package tripcompleted

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	kafkax "github.com/fumoid/x-course-avito/internal/infra/kafka"
)

const (
	headerEventType   = "event_type"
	headerEventID     = "event_id"
	headerContentType = "content-type"
	contentJSON       = "application/json"
	spanPublish       = "publish"
	attrDestination   = "messaging.destination.name"
)

type (
	syncProducer interface {
		ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults
	}

	busMetrics interface {
		PublishDuration(ctx context.Context, seconds float64, destination string)
		EventPublished(ctx context.Context, eventType, result string)
	}

	logger interface {
		ErrorContext(ctx context.Context, msg string, args ...any)
	}

	idGenerator interface {
		New() uuid.UUID
	}

	clock interface {
		Now() time.Time
	}
)

type Publisher struct {
	producer syncProducer
	topic    string
	timeout  time.Duration
	metrics  busMetrics
	log      logger
	tracer   trace.Tracer
	ids      idGenerator
	clock    clock
}

func New(
	producer syncProducer,
	topic string,
	timeout time.Duration,
	metrics busMetrics,
	log logger,
	tracer trace.Tracer,
	ids idGenerator,
	clock clock,
) *Publisher {
	return &Publisher{
		producer: producer,
		topic:    topic,
		timeout:  timeout,
		metrics:  metrics,
		log:      log,
		tracer:   tracer,
		ids:      ids,
		clock:    clock,
	}
}

func (p *Publisher) TripCompleted(ctx context.Context, trip domain.Trip) error {
	event := NewEvent(trip, p.ids.New(), p.clock.Now())
	payload, err := json.Marshal(event)
	if err != nil {
		p.recordError(ctx, err)
		return fmt.Errorf("marshal trip.completed: %w", err)
	}

	record := &kgo.Record{
		Topic: p.topic,
		Key:   []byte(trip.ID.String()),
		Value: payload,
		Headers: []kgo.RecordHeader{
			{Key: headerEventType, Value: []byte(EventType)},
			{Key: headerEventID, Value: []byte(event.EventID)},
			{Key: headerContentType, Value: []byte(contentJSON)},
		},
	}

	ctx, span := p.tracer.Start(ctx, spanPublish,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String(attrDestination, p.topic)),
	)
	defer span.End()
	otel.GetTextMapPropagator().Inject(ctx, kafkax.RecordCarrier{Rec: record})

	produceCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	start := time.Now()
	err = p.producer.ProduceSync(produceCtx, record).FirstErr()
	if p.metrics != nil {
		p.metrics.PublishDuration(ctx, time.Since(start).Seconds(), p.topic)
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "publish failed")
		p.recordError(ctx, err)
		return fmt.Errorf("publish trip.completed: %w", err)
	}
	if p.metrics != nil {
		p.metrics.EventPublished(ctx, EventType, "ok")
	}
	return nil
}

func (p *Publisher) recordError(ctx context.Context, err error) {
	if p.metrics != nil {
		p.metrics.EventPublished(ctx, EventType, "error")
	}
	if p.log != nil {
		p.log.ErrorContext(ctx, "publish trip.completed failed", "error", err)
	}
}
