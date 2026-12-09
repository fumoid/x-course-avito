package tripcompleted_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	"github.com/fumoid/x-course-avito/internal/producer/tripcompleted"
)

type stubFinish struct {
	trip domain.Trip
	err  error
}

func (s stubFinish) Execute(_ context.Context, _ uuid.UUID) (domain.Trip, error) {
	return s.trip, s.err
}

type stubPublisher struct {
	called bool
	err    error
}

func (s *stubPublisher) TripCompleted(_ context.Context, _ domain.Trip) error {
	s.called = true
	return s.err
}

func TestHookSuccessPublishes(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	pub := &stubPublisher{}
	hook := tripcompleted.Wrap(stubFinish{trip: domain.Trip{ID: id, Status: domain.StatusCompleted}}, pub, nil)
	got, err := hook.Execute(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || !pub.called {
		t.Fatalf("got=%+v called=%v", got, pub.called)
	}
}

func TestHookPublishErrorStillReturnsTrip(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	pub := &stubPublisher{err: errors.New("kafka down")}
	hook := tripcompleted.Wrap(stubFinish{trip: domain.Trip{ID: id}}, pub, nil)
	got, err := hook.Execute(context.Background(), id)
	if err != nil {
		t.Fatalf("client must get success, got %v", err)
	}
	if got.ID != id || !pub.called {
		t.Fatalf("got %+v", got)
	}
}

func TestHookInnerErrorSkipsPublish(t *testing.T) {
	t.Parallel()
	pub := &stubPublisher{}
	hook := tripcompleted.Wrap(stubFinish{err: domain.ErrTripNotFound}, pub, nil)
	_, err := hook.Execute(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrTripNotFound) {
		t.Fatalf("got %v", err)
	}
	if pub.called {
		t.Fatal("must not publish on error")
	}
}

type stubCloser struct{ n int }

func (s *stubCloser) CloseTrip(uuid.UUID) { s.n++ }

func TestHookClosesWatchers(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	closer := &stubCloser{}
	hook := tripcompleted.Wrap(stubFinish{trip: domain.Trip{ID: id}}, &stubPublisher{}, closer)
	if _, err := hook.Execute(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if closer.n != 1 {
		t.Fatalf("CloseTrip calls = %d", closer.n)
	}
}
