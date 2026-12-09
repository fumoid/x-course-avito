package tripcommands

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/trace/noop"
)

type fakeKafka struct {
	produced   []*kgo.Record
	committed  []*kgo.Record
	produceErr error
}

func (f *fakeKafka) PollFetches(context.Context) kgo.Fetches { return nil }
func (f *fakeKafka) AllowRebalance()                         {}
func (f *fakeKafka) ProduceSync(_ context.Context, rs ...*kgo.Record) kgo.ProduceResults {
	f.produced = append(f.produced, rs...)
	if f.produceErr != nil {
		return kgo.ProduceResults{{Err: f.produceErr}}
	}
	out := make(kgo.ProduceResults, 0, len(rs))
	for _, rec := range rs {
		out = append(out, kgo.ProduceResult{Record: rec})
	}
	return out
}

func (f *fakeKafka) CommitRecords(_ context.Context, rs ...*kgo.Record) error {
	f.committed = append(f.committed, rs...)
	return nil
}

type seqHandler struct {
	errs []error
	n    int
}

func (s *seqHandler) Handle(context.Context, []byte) error {
	if s.n >= len(s.errs) {
		return nil
	}
	err := s.errs[s.n]
	s.n++
	return err
}

type nopMetrics struct{}

func (nopMetrics) CommandConsumed(context.Context, string) {}

type nopLog struct{}

func (nopLog) InfoContext(context.Context, string, ...any)  {}
func (nopLog) ErrorContext(context.Context, string, ...any) {}

func headerValue(rec *kgo.Record, key string) string {
	for _, h := range rec.Headers {
		if h.Key == key {
			return string(h.Value)
		}
	}
	return ""
}

func TestProcessRecordSendsDLQAndCommits(t *testing.T) {
	t.Parallel()
	bus := &fakeKafka{}
	handler := &seqHandler{errs: []error{errors.New("boom"), nil}}
	c := NewConsumer(
		bus,
		handler,
		nopMetrics{},
		nopLog{},
		noop.NewTracerProvider().Tracer("test"),
		"trip.commands.v1",
		"trip-service",
		"trip.commands.v1.dlq",
		time.Second,
	)
	bad := &kgo.Record{Topic: "trip.commands.v1", Partition: 2, Offset: 9, Key: []byte("driver"), Value: []byte("{")}
	good := &kgo.Record{Topic: "trip.commands.v1", Partition: 2, Offset: 10, Value: []byte(`{}`)}
	c.processRecord(context.Background(), bad)
	c.processRecord(context.Background(), good)

	if len(bus.produced) != 1 {
		t.Fatalf("dlq records = %d", len(bus.produced))
	}
	dlq := bus.produced[0]
	if dlq.Topic != "trip.commands.v1.dlq" {
		t.Fatalf("topic = %s", dlq.Topic)
	}
	if string(dlq.Key) != "driver" || string(dlq.Value) != "{" {
		t.Fatalf("payload mutated: key=%s value=%s", dlq.Key, dlq.Value)
	}
	if headerValue(dlq, headerDLQReason) == "" || headerValue(dlq, headerDLQError) == "" {
		t.Fatalf("headers = %+v", dlq.Headers)
	}
	if headerValue(dlq, headerDLQOriginalTopic) != "trip.commands.v1" {
		t.Fatalf("original topic = %s", headerValue(dlq, headerDLQOriginalTopic))
	}
	if headerValue(dlq, headerDLQOriginalPartition) != "2" || headerValue(dlq, headerDLQOriginalOffset) != "9" {
		t.Fatalf("origin = %s/%s", headerValue(dlq, headerDLQOriginalPartition), headerValue(dlq, headerDLQOriginalOffset))
	}
	if headerValue(dlq, headerDLQOccurredAt) == "" {
		t.Fatal("missing occurred_at")
	}
	if len(bus.committed) != 2 {
		t.Fatalf("commits = %d, bad message must not block the next one", len(bus.committed))
	}
}

func TestProcessRecordDoesNotCommitWhenDLQFails(t *testing.T) {
	t.Parallel()
	bus := &fakeKafka{produceErr: errors.New("dlq down")}
	c := NewConsumer(
		bus,
		&seqHandler{errs: []error{errors.New("boom")}},
		nopMetrics{},
		nopLog{},
		noop.NewTracerProvider().Tracer("test"),
		"trip.commands.v1",
		"trip-service",
		"trip.commands.v1.dlq",
		time.Second,
	)
	c.processRecord(context.Background(), &kgo.Record{Topic: "trip.commands.v1", Offset: 1, Value: []byte("x")})
	if len(bus.committed) != 0 {
		t.Fatal("must not commit if dlq publish failed")
	}
}
