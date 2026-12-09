package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Client struct {
	inner *kgo.Client
	adm   *kadm.Client
	group string
}

func New(brokers []string, group, commandsTopic string) (*Client, error) {
	inner, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(commandsTopic),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.RequiredAcks(kgo.AllISRAcks()),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka client: %w", err)
	}
	return &Client{inner: inner, adm: kadm.NewClient(inner), group: group}, nil
}

func (c *Client) Inner() *kgo.Client {
	return c.inner
}

func (c *Client) Close() {
	if c == nil || c.inner == nil {
		return
	}
	c.inner.Close()
}

func (c *Client) Lag(ctx context.Context) (int64, error) {
	if c == nil || c.adm == nil {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	lags, err := c.adm.Lag(ctx, c.group)
	if err != nil {
		return 0, err
	}
	var total int64
	lags.Each(func(group kadm.DescribedGroupLag) {
		for _, topicLag := range group.Lag {
			for _, partition := range topicLag {
				if partition.Lag > 0 {
					total += partition.Lag
				}
			}
		}
	})
	return total, nil
}
