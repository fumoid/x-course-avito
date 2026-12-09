package push

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pushv1 "github.com/fumoid/x-course-avito/internal/generated/push/v1"
	"github.com/fumoid/x-course-avito/internal/grpc/interceptor"
)

type logger interface {
	WarnContext(ctx context.Context, msg string, args ...any)
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type rpcMetrics interface {
	ClientDuration(ctx context.Context, seconds float64, method, status string)
	ServerDuration(ctx context.Context, seconds float64, method, status string)
}

type pusher interface {
	SendPush(ctx context.Context, in *pushv1.SendPushRequest, opts ...grpc.CallOption) (*pushv1.SendPushResponse, error)
}

type Client struct {
	conn    *grpc.ClientConn
	api     pusher
	timeout time.Duration
	log     logger
}

func New(addr string, timeout time.Duration, log logger, metrics rpcMetrics) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithUnaryInterceptor(interceptor.UnaryClientMetrics(metrics)),
	)
	if err != nil {
		return nil, fmt.Errorf("dial push service: %w", err)
	}
	return &Client{
		conn:    conn,
		api:     pushv1.NewPushServiceClient(conn),
		timeout: timeout,
		log:     log,
	}, nil
}

func NewWithAPI(api pusher, timeout time.Duration, log logger) *Client {
	return &Client{api: api, timeout: timeout, log: log}
}

func (c *Client) RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.api.SendPush(ctx, &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID.String()},
	})
	if err == nil {
		return nil
	}
	code := status.Code(err)
	c.logCode(ctx, tripID, code, err)
	return fmt.Errorf("push service SendPush: %w", err)
}

func (c *Client) logCode(ctx context.Context, tripID uuid.UUID, code codes.Code, err error) {
	if c.log == nil {
		return
	}
	args := []any{"grpc_code", code.String(), "error", err, "trip_id", tripID.String()}
	switch code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		c.log.WarnContext(ctx, "push service unavailable", args...)
	default:
		c.log.ErrorContext(ctx, "push service error", args...)
	}
}

func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}
