package interceptor

import "context"

type logger interface {
	InfoContext(ctx context.Context, msg string, args ...any)
	ErrorContext(ctx context.Context, msg string, args ...any)
}

type rpcMetrics interface {
	ServerDuration(ctx context.Context, seconds float64, method, status string)
	ClientDuration(ctx context.Context, seconds float64, method, status string)
}
