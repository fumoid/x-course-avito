package tripcommands_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/fumoid/x-course-avito/internal/consumer/tripcommands"
	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
)

type stubCreate struct {
	n    int
	id   uuid.UUID
	err  error
	last createuc.Command
}

func (s *stubCreate) Execute(_ context.Context, cmd createuc.Command) (createuc.Result, error) {
	s.n++
	s.last = cmd
	if s.err != nil {
		return createuc.Result{}, s.err
	}
	return createuc.Result{Trip: domain.Trip{ID: s.id, DriverID: cmd.DriverID}}, nil
}

type stubTx struct{}

func (stubTx) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type stubStore struct {
	existing map[uuid.UUID]uuid.UUID
	saved    []uuid.UUID
}

func (s *stubStore) LockCommand(context.Context, uuid.UUID) error { return nil }

func (s *stubStore) FindProcessedCommand(_ context.Context, commandID uuid.UUID) (*uuid.UUID, error) {
	if tripID, ok := s.existing[commandID]; ok {
		id := tripID
		return &id, nil
	}
	return nil, nil
}

func (s *stubStore) SaveProcessedCommand(_ context.Context, commandID, _ uuid.UUID) error {
	s.saved = append(s.saved, commandID)
	if s.existing == nil {
		s.existing = map[uuid.UUID]uuid.UUID{}
	}
	s.existing[commandID] = uuid.New()
	return nil
}

type stubMetrics struct{ results []string }

func (s *stubMetrics) CommandConsumed(_ context.Context, result string) {
	s.results = append(s.results, result)
}

func validPayload(commandID, driverID uuid.UUID) []byte {
	body := map[string]any{
		"command_id": commandID.String(),
		"user_id":    uuid.MustParse("5cb72c04-7650-45c9-a79b-bcdba0631e0c").String(),
		"driver_id":  driverID.String(),
		"start_point": map[string]any{
			"latitude":  59.9398,
			"longitude": 30.3146,
		},
		"end_point": map[string]any{
			"latitude":  59.9290,
			"longitude": 30.3626,
		},
		"price":     1450,
		"issued_at": "2026-08-24T12:00:00Z",
	}
	raw, _ := json.Marshal(body)
	return raw
}

func TestHandleCreatesTrip(t *testing.T) {
	t.Parallel()
	commandID := uuid.New()
	driverID := uuid.New()
	create := &stubCreate{id: uuid.New()}
	store := &stubStore{}
	metrics := &stubMetrics{}
	h := tripcommands.NewHandler(create, stubTx{}, store, metrics)
	if err := h.Handle(context.Background(), validPayload(commandID, driverID)); err != nil {
		t.Fatal(err)
	}
	if create.n != 1 || create.last.DriverID != driverID {
		t.Fatalf("create calls = %d cmd = %+v", create.n, create.last)
	}
	if len(store.saved) != 1 || store.saved[0] != commandID {
		t.Fatalf("saved = %v", store.saved)
	}
	if len(metrics.results) != 1 || metrics.results[0] != "ok" {
		t.Fatalf("metrics = %v", metrics.results)
	}
}

func TestHandleDuplicate(t *testing.T) {
	t.Parallel()
	commandID := uuid.New()
	create := &stubCreate{id: uuid.New()}
	store := &stubStore{existing: map[uuid.UUID]uuid.UUID{commandID: uuid.New()}}
	metrics := &stubMetrics{}
	h := tripcommands.NewHandler(create, stubTx{}, store, metrics)
	if err := h.Handle(context.Background(), validPayload(commandID, uuid.New())); err != nil {
		t.Fatal(err)
	}
	if create.n != 0 {
		t.Fatalf("create must not run, n=%d", create.n)
	}
	if len(metrics.results) != 1 || metrics.results[0] != "duplicate" {
		t.Fatalf("metrics = %v", metrics.results)
	}
}

func TestHandleDriverBusyGoesToCaller(t *testing.T) {
	t.Parallel()
	create := &stubCreate{err: domain.ErrDriverBusy}
	h := tripcommands.NewHandler(create, stubTx{}, &stubStore{}, &stubMetrics{})
	err := h.Handle(context.Background(), validPayload(uuid.New(), uuid.New()))
	if !errors.Is(err, domain.ErrDriverBusy) {
		t.Fatalf("got %v", err)
	}
}

func TestHandleInvalidJSON(t *testing.T) {
	t.Parallel()
	h := tripcommands.NewHandler(&stubCreate{}, stubTx{}, &stubStore{}, &stubMetrics{})
	if err := h.Handle(context.Background(), []byte("{")); err == nil {
		t.Fatal("expected decode error")
	}
}
