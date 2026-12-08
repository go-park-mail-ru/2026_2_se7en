package grpcerrors

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Rule struct {
	Target  error
	Code    codes.Code
	Message string
}

func ToStatus(err error, fallback string, rules ...Rule) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, context.Canceled.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, context.DeadlineExceeded.Error())
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "57014":
			return status.Error(codes.DeadlineExceeded, "database operation timed out")
		case "55P03":
			return status.Error(codes.Unavailable, "database is busy; retry later")
		}
	}
	for _, rule := range rules {
		if rule.Target != nil && errors.Is(err, rule.Target) {
			return status.Error(rule.Code, rule.Message)
		}
	}
	return status.Error(codes.Internal, fallback)
}
