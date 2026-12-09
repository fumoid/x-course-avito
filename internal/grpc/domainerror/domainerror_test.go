package domainerror_test

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	"github.com/fumoid/x-course-avito/internal/grpc/domainerror"
)

func TestMap(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"nil", nil, codes.OK},
		{"validation", domain.NewValidationError("user_id", "must be a UUID"), codes.InvalidArgument},
		{"not found", fmt.Errorf("get trip: %w", domain.ErrTripNotFound), codes.NotFound},
		{"completed", domain.ErrTripCompleted, codes.FailedPrecondition},
		{"driver busy", domain.ErrDriverBusy, codes.AlreadyExists},
		{"internal", errors.New("sql: boom"), codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := domainerror.Map(tc.err)
			if tc.err == nil {
				if got != nil {
					t.Fatalf("got %v", got)
				}
				return
			}
			if status.Code(got) != tc.code {
				t.Fatalf("code = %s want %s", status.Code(got), tc.code)
			}
			if tc.code == codes.Internal && status.Convert(got).Message() == "sql: boom" {
				t.Fatal("leaked internal error")
			}
		})
	}
}
