package interceptor

import (
	"context"
	"path"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func UnaryLogging(log logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			rec := recover()
			if rec != nil {
				err = status.Error(codes.Internal, "internal error")
			}
			logRPC(ctx, log, info.FullMethod, start, err)
			if rec != nil {
				panic(rec)
			}
		}()
		return handler(ctx, req)
	}
}

func StreamLogging(log logger) grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
		start := time.Now()
		defer func() {
			rec := recover()
			if rec != nil {
				err = status.Error(codes.Internal, "internal error")
			}
			logRPC(ss.Context(), log, info.FullMethod, start, err)
			if rec != nil {
				panic(rec)
			}
		}()
		return handler(srv, ss)
	}
}

func logRPC(ctx context.Context, log logger, fullMethod string, start time.Time, err error) {
	if log == nil {
		return
	}
	code := status.Code(err)
	args := []any{
		"rpc_method", methodName(fullMethod),
		"grpc_code", code.String(),
		"duration_ms", time.Since(start).Milliseconds(),
	}
	if code == codes.Internal || code == codes.Unknown {
		log.ErrorContext(ctx, "grpc request handled", args...)
		return
	}
	log.InfoContext(ctx, "grpc request handled", args...)
}

func methodName(fullMethod string) string {
	if fullMethod == "" {
		return fullMethod
	}
	return path.Base(fullMethod)
}
