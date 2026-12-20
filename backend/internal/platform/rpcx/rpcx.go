// Package rpcx is what every Connect service shares: the one place that turns
// errors into Connect codes, and a few conversions.
package rpcx

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"messwerk/internal/kernel"
)

var codes = map[kernel.Kind]connect.Code{
	kernel.Invalid:         connect.CodeInvalidArgument,
	kernel.NotFound:        connect.CodeNotFound,
	kernel.Unauthenticated: connect.CodeUnauthenticated,
	kernel.Precondition:    connect.CodeFailedPrecondition,
	kernel.Conflict:        connect.CodeAborted,
	kernel.Exhausted:       connect.CodeResourceExhausted,
}

// MapErrors is the outermost interceptor: handlers return the core's errors
// as they are. A refusal keeps its text; anything else is logged and answered
// without details.
func MapErrors(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		err := next(ctx, spec, stream)
		if err == nil {
			return nil
		}
		if ke := (*kernel.Error)(nil); errors.As(err, &ke) {
			return connect.NewError(codes[ke.Kind], ke.Msg)
		}
		if ce := (*connect.Error)(nil); errors.As(err, &ce) {
			return err // from Connect itself, e.g. a message that is too large
		}
		if errors.Is(err, context.Canceled) {
			return connect.NewError(connect.CodeCanceled, "canceled")
		}
		slog.Error("request failed", "procedure", spec.Procedure, "err", err)
		return connect.NewError(connect.CodeInternal, "internal error")
	}
}

// ID parses an id of a request. What is no id cannot exist.
func ID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return id, kernel.Fail(kernel.NotFound, "there is nothing with the id %q", s)
	}
	return id, nil
}

// Time converts a time; zero becomes "not set".
func Time(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}
