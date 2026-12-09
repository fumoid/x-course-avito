package interceptor

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func UnaryMetrics(metrics rpcMetrics) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			rec := recover()
			if rec != nil {
				err = status.Error(codes.Internal, "internal error")
			}
			recordServer(ctx, metrics, info.FullMethod, start, err)
			if rec != nil {
				panic(rec)
			}
		}()
		return handler(ctx, req)
	}
}

func StreamMetrics(metrics rpcMetrics) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		start := time.Now()
		defer func() {
			rec := recover()
			if rec != nil {
				err = status.Error(codes.Internal, "internal error")
			}
			recordServer(ss.Context(), metrics, info.FullMethod, start, err)
			if rec != nil {
				panic(rec)
			}
		}()
		return handler(srv, ss)
	}
}

func UnaryClientMetrics(metrics rpcMetrics) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		start := time.Now()
		err := invoker(ctx, method, req, reply, cc, opts...)
		if metrics != nil {
			metrics.ClientDuration(ctx, time.Since(start).Seconds(), methodName(method), status.Code(err).String())
		}
		return err
	}
}

func recordServer(ctx context.Context, metrics rpcMetrics, fullMethod string, start time.Time, err error) {
	if metrics == nil {
		return
	}
	metrics.ServerDuration(ctx, time.Since(start).Seconds(), methodName(fullMethod), status.Code(err).String())
}
