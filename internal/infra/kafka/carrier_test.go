package kafka_test

import (
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	kafkax "github.com/fumoid/x-course-avito/internal/infra/kafka"
)

func TestRecordCarrier(t *testing.T) {
	t.Parallel()
	rec := &kgo.Record{}
	c := kafkax.RecordCarrier{Rec: rec}
	c.Set("traceparent", "00-aaa-bbb-01")
	if c.Get("traceparent") != "00-aaa-bbb-01" {
		t.Fatalf("get = %s", c.Get("traceparent"))
	}
	c.Set("traceparent", "00-ccc-ddd-01")
	if c.Get("traceparent") != "00-ccc-ddd-01" {
		t.Fatalf("replace = %s", c.Get("traceparent"))
	}
	if len(c.Keys()) != 1 {
		t.Fatalf("keys = %v", c.Keys())
	}
}
