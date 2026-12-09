package positions_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/goleak"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	realtime "github.com/fumoid/x-course-avito/internal/realtime/positions"
	createpos "github.com/fumoid/x-course-avito/internal/usecase/trip/position/create"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestHubDeliversToAllSubscribers(t *testing.T) {
	t.Parallel()
	hub := realtime.NewHub(4)
	tripID := uuid.New()
	a := hub.Subscribe(tripID)
	b := hub.Subscribe(tripID)
	pos := domain.Position{ID: 1, TripID: tripID, Latitude: 1, Longitude: 2}
	hub.Publish(pos)
	gotA := <-a.C()
	gotB := <-b.C()
	if gotA.ID != 1 || gotB.ID != 1 {
		t.Fatalf("a=%+v b=%+v", gotA, gotB)
	}
	hub.Unsubscribe(a)
	hub.Unsubscribe(b)
}

func TestHubClosesOnFinish(t *testing.T) {
	t.Parallel()
	hub := realtime.NewHub(4)
	tripID := uuid.New()
	sub := hub.Subscribe(tripID)
	hub.CloseTrip(tripID)
	select {
	case <-sub.Done():
	default:
		t.Fatal("expected close after finish")
	}
}

func TestHubDropsSlowSubscriber(t *testing.T) {
	t.Parallel()
	hub := realtime.NewHub(1)
	tripID := uuid.New()
	slow := hub.Subscribe(tripID)
	fast := hub.Subscribe(tripID)
	hub.Publish(domain.Position{ID: 1, TripID: tripID})
	<-fast.C()
	hub.Publish(domain.Position{ID: 2, TripID: tripID})
	select {
	case <-slow.Done():
		if !errors.Is(slow.Err(), realtime.ErrSlowSubscriber) {
			t.Fatalf("err = %v", slow.Err())
		}
	default:
		t.Fatal("expected overflow close")
	}
	got := <-fast.C()
	if got.ID != 2 {
		t.Fatalf("fast got %+v", got)
	}
	hub.Unsubscribe(fast)
}

func TestHubCloseUnsubscribesAll(t *testing.T) {
	t.Parallel()
	hub := realtime.NewHub(2)
	tripID := uuid.New()
	sub := hub.Subscribe(tripID)
	hub.Close()
	select {
	case <-sub.Done():
	default:
		t.Fatal("expected close on hub shutdown")
	}
}

type stubSaver struct{ pos domain.Position }

func (s stubSaver) Execute(context.Context, createpos.Command) (domain.Position, error) {
	return s.pos, nil
}

func TestFanoutPublishes(t *testing.T) {
	t.Parallel()
	hub := realtime.NewHub(2)
	tripID := uuid.New()
	sub := hub.Subscribe(tripID)
	fanout := realtime.NewFanout(stubSaver{pos: domain.Position{ID: 9, TripID: tripID}}, hub)
	got, err := fanout.Execute(context.Background(), createpos.Command{TripID: tripID})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 9 {
		t.Fatalf("id = %d", got.ID)
	}
	published := <-sub.C()
	if published.ID != 9 {
		t.Fatalf("published = %+v", published)
	}
	hub.Unsubscribe(sub)
}
