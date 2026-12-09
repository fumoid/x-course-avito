package tripcommands

import (
	"context"
	"runtime/debug"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	kafkax "github.com/fumoid/x-course-avito/internal/infra/kafka"
)

const (
	spanConsume     = "consume"
	attrDestination = "messaging.destination.name"
)

type (
	fetcher interface {
		PollFetches(ctx context.Context) kgo.Fetches
		AllowRebalance()
		ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults
		CommitRecords(ctx context.Context, rs ...*kgo.Record) error
	}

	commandHandler interface {
		Handle(ctx context.Context, payload []byte) error
	}
)

type Consumer struct {
	client   fetcher
	handler  commandHandler
	metrics  busMetrics
	log      logger
	tracer   trace.Tracer
	dlqTopic string
	topic    string
	group    string
	timeout  time.Duration
}

func NewConsumer(
	client fetcher,
	handler commandHandler,
	metrics busMetrics,
	log logger,
	tracer trace.Tracer,
	topic, group, dlqTopic string,
	timeout time.Duration,
) *Consumer {
	return &Consumer{
		client:   client,
		handler:  handler,
		metrics:  metrics,
		log:      log,
		tracer:   tracer,
		dlqTopic: dlqTopic,
		topic:    topic,
		group:    group,
		timeout:  timeout,
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	c.log.InfoContext(ctx, "commands consumer started", "topic", c.topic, "group", c.group)
	defer c.log.InfoContext(context.WithoutCancel(ctx), "commands consumer stopped")

	for {
		fetches := c.client.PollFetches(ctx)
		if fetches.IsClientClosed() {
			return nil
		}
		c.processFetches(ctx, fetches)
		c.client.AllowRebalance()
		if ctx.Err() != nil {
			return nil
		}
	}
}

func (c *Consumer) processFetches(ctx context.Context, fetches kgo.Fetches) {
	fetches.EachError(func(topic string, partition int32, err error) {
		if c.log != nil {
			c.log.ErrorContext(ctx, "kafka fetch error", "topic", topic, "partition", partition, "error", err)
		}
	})

	var wg sync.WaitGroup
	fetches.EachPartition(func(p kgo.FetchTopicPartition) {
		if len(p.Records) == 0 {
			return
		}
		wg.Add(1)
		go func(p kgo.FetchTopicPartition) {
			defer wg.Done()
			c.processPartition(ctx, p)
		}(p)
	})
	wg.Wait()
}

func (c *Consumer) processPartition(ctx context.Context, p kgo.FetchTopicPartition) {
	defer func() {
		if rec := recover(); rec != nil && c.log != nil {
			c.log.ErrorContext(ctx, "panic recovered", "panic", rec, "stack", string(debug.Stack()))
		}
	}()
	for _, rec := range p.Records {
		c.processRecord(ctx, rec)
	}
}

func (c *Consumer) processRecord(parent context.Context, rec *kgo.Record) {
	handleCtx := otel.GetTextMapPropagator().Extract(context.WithoutCancel(parent), kafkax.RecordCarrier{Rec: rec})
	handleCtx, span := c.tracer.Start(handleCtx, spanConsume,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String(attrDestination, rec.Topic)),
	)
	defer span.End()

	err := c.handler.Handle(handleCtx, rec.Value)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "command failed")
		if !c.sendDLQ(handleCtx, rec, err) {
			return
		}
		if c.metrics != nil {
			c.metrics.CommandConsumed(handleCtx, resultDLQ)
		}
	}
	if commitErr := c.client.CommitRecords(handleCtx, rec); commitErr != nil && c.log != nil {
		c.log.ErrorContext(handleCtx, "commit command offset failed", "error", commitErr, "offset", rec.Offset)
	}
}

func (c *Consumer) sendDLQ(ctx context.Context, rec *kgo.Record, handleErr error) bool {
	record := dlqRecord(c.dlqTopic, rec, handleErr, time.Now().UTC())
	produceCtx := ctx
	if c.timeout > 0 {
		var cancel context.CancelFunc
		produceCtx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	if err := c.client.ProduceSync(produceCtx, record).FirstErr(); err != nil {
		if c.log != nil {
			c.log.ErrorContext(ctx, "command dlq publish failed", "error", err, "offset", rec.Offset)
		}
		return false
	}
	if c.log != nil {
		c.log.ErrorContext(ctx, "command sent to dlq",
			"error", handleErr,
			"topic", rec.Topic,
			"partition", rec.Partition,
			"offset", rec.Offset,
		)
	}
	return true
}
