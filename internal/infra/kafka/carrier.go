package kafka

import "github.com/twmb/franz-go/pkg/kgo"

type RecordCarrier struct {
	Rec *kgo.Record
}

func (c RecordCarrier) Get(key string) string {
	for _, header := range c.Rec.Headers {
		if header.Key == key {
			return string(header.Value)
		}
	}
	return ""
}

func (c RecordCarrier) Set(key, value string) {
	for i, header := range c.Rec.Headers {
		if header.Key == key {
			c.Rec.Headers[i].Value = []byte(value)
			return
		}
	}
	c.Rec.Headers = append(c.Rec.Headers, kgo.RecordHeader{Key: key, Value: []byte(value)})
}

func (c RecordCarrier) Keys() []string {
	keys := make([]string, 0, len(c.Rec.Headers))
	for _, header := range c.Rec.Headers {
		keys = append(keys, header.Key)
	}
	return keys
}
