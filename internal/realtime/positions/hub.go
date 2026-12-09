package positions

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	createpos "github.com/fumoid/x-course-avito/internal/usecase/trip/position/create"
)

var ErrSlowSubscriber = errors.New("position subscriber buffer overflow")

type Sub struct {
	id   uuid.UUID
	ch   chan domain.Position
	done chan struct{}
	err  error
	once sync.Once
}

func (s *Sub) C() <-chan domain.Position {
	return s.ch
}

func (s *Sub) Done() <-chan struct{} {
	return s.done
}

func (s *Sub) Err() error {
	return s.err
}

func (s *Sub) close(err error) {
	s.once.Do(func() {
		s.err = err
		close(s.done)
		close(s.ch)
	})
}

type Hub struct {
	mu     sync.Mutex
	subs   map[uuid.UUID]map[*Sub]struct{}
	closed bool
	buffer int
}

func NewHub(buffer int) *Hub {
	if buffer < 1 {
		buffer = 1
	}
	return &Hub{
		subs:   make(map[uuid.UUID]map[*Sub]struct{}),
		buffer: buffer,
	}
}

func (h *Hub) Subscribe(tripID uuid.UUID) *Sub {
	sub := &Sub{
		id:   tripID,
		ch:   make(chan domain.Position, h.buffer),
		done: make(chan struct{}),
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		sub.close(nil)
		return sub
	}
	group, ok := h.subs[tripID]
	if !ok {
		group = make(map[*Sub]struct{})
		h.subs[tripID] = group
	}
	group[sub] = struct{}{}
	return sub
}

func (h *Hub) Unsubscribe(sub *Sub) {
	if sub == nil {
		return
	}
	h.mu.Lock()
	h.removeLocked(sub)
	h.mu.Unlock()
	sub.close(nil)
}

func (h *Hub) Publish(position domain.Position) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	for sub := range h.subs[position.TripID] {
		select {
		case sub.ch <- position:
		default:
			h.removeLocked(sub)
			sub.close(ErrSlowSubscriber)
		}
	}
}

func (h *Hub) CloseTrip(tripID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closeGroupLocked(tripID)
}

func (h *Hub) Count(tripID uuid.UUID) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs[tripID])
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for tripID := range h.subs {
		h.closeGroupLocked(tripID)
	}
}

func (h *Hub) closeGroupLocked(tripID uuid.UUID) {
	for sub := range h.subs[tripID] {
		sub.close(nil)
	}
	delete(h.subs, tripID)
}

func (h *Hub) removeLocked(sub *Sub) {
	group, ok := h.subs[sub.id]
	if !ok {
		return
	}
	delete(group, sub)
	if len(group) == 0 {
		delete(h.subs, sub.id)
	}
}

type positionSaver interface {
	Execute(ctx context.Context, cmd createpos.Command) (domain.Position, error)
}

// Fanout wraps position create so HTTP and gRPC both notify watchers.
type Fanout struct {
	inner positionSaver
	hub   *Hub
}

func NewFanout(inner positionSaver, hub *Hub) *Fanout {
	return &Fanout{inner: inner, hub: hub}
}

func (f *Fanout) Execute(ctx context.Context, cmd createpos.Command) (domain.Position, error) {
	position, err := f.inner.Execute(ctx, cmd)
	if err != nil {
		return domain.Position{}, err
	}
	if f.hub != nil {
		f.hub.Publish(position)
	}
	return position, nil
}
