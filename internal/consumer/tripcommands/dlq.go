package tripcommands

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
)

const (
	headerDLQReason            = "dlq.reason"
	headerDLQError             = "dlq.error"
	headerDLQOriginalTopic     = "dlq.original_topic"
	headerDLQOriginalPartition = "dlq.original_partition"
	headerDLQOriginalOffset    = "dlq.original_offset"
	headerDLQOccurredAt        = "dlq.occurred_at"

	reasonDecode     = "decode"
	reasonValidation = "validation"
	reasonHandler    = "handler"
)

func dlqRecord(topic string, src *kgo.Record, handleErr error, occurredAt time.Time) *kgo.Record {
	headers := make([]kgo.RecordHeader, 0, len(src.Headers)+6)
	headers = append(headers, src.Headers...)
	headers = append(headers,
		kgo.RecordHeader{Key: headerDLQReason, Value: []byte(dlqReason(handleErr))},
		kgo.RecordHeader{Key: headerDLQError, Value: []byte(errorText(handleErr))},
		kgo.RecordHeader{Key: headerDLQOriginalTopic, Value: []byte(src.Topic)},
		kgo.RecordHeader{Key: headerDLQOriginalPartition, Value: []byte(strconv.Itoa(int(src.Partition)))},
		kgo.RecordHeader{Key: headerDLQOriginalOffset, Value: []byte(strconv.FormatInt(src.Offset, 10))},
		kgo.RecordHeader{Key: headerDLQOccurredAt, Value: []byte(occurredAt.UTC().Format(time.RFC3339))},
	)
	return &kgo.Record{
		Topic:   topic,
		Key:     append([]byte(nil), src.Key...),
		Value:   append([]byte(nil), src.Value...),
		Headers: headers,
	}
}

func dlqReason(err error) string {
	var verr domain.ValidationError
	switch {
	case errors.As(err, &verr):
		return reasonValidation
	case err != nil && (strings.Contains(err.Error(), "decode command") || strings.Contains(err.Error(), "empty command payload")):
		return reasonDecode
	default:
		return reasonHandler
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
