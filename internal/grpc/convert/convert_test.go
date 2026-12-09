package convert_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	"github.com/fumoid/x-course-avito/internal/grpc/convert"
)

func TestTripRoundTrip(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC)
	finished := started.Add(18 * time.Minute)
	last := started.Add(5 * time.Minute)
	entity := domain.Trip{
		ID:             uuid.MustParse("1f0a9c62-4a1c-4f2e-9d33-2a4bb0f0b111"),
		UserID:         uuid.MustParse("5cb72c04-7650-45c9-a79b-bcdba0631e0c"),
		DriverID:       uuid.MustParse("8860b315-ec86-42eb-a17c-7c163d721ff5"),
		StartLat:       59.9398,
		StartLon:       30.3146,
		EndLat:         59.929,
		EndLon:         30.3626,
		Price:          1450,
		Status:         domain.StatusCompleted,
		StartedAt:      started,
		FinishedAt:     &finished,
		LastPositionAt: &last,
	}
	proto := convert.Trip(entity)
	if proto.GetId() != entity.ID.String() {
		t.Fatalf("id = %s", proto.GetId())
	}
	if proto.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Fatalf("status = %v", proto.GetStatus())
	}
	if !proto.GetFinishedAt().AsTime().Equal(finished) {
		t.Fatalf("finished_at = %v", proto.GetFinishedAt())
	}
	if !proto.GetLastPositionAt().AsTime().Equal(last) {
		t.Fatalf("last_position_at = %v", proto.GetLastPositionAt())
	}
}

func TestTripNilTimes(t *testing.T) {
	t.Parallel()
	proto := convert.Trip(domain.Trip{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		DriverID:  uuid.New(),
		Status:    domain.StatusActive,
		StartedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if proto.FinishedAt != nil {
		t.Fatalf("finished_at = %v", proto.FinishedAt)
	}
	if proto.LastPositionAt != nil {
		t.Fatalf("last_position_at = %v", proto.LastPositionAt)
	}
	if convert.Timestamp(time.Time{}) != nil {
		t.Fatal("zero time must map to nil")
	}
	if !convert.Time(nil).IsZero() {
		t.Fatal("nil timestamp must map to zero time")
	}
}

func TestCreateCommandValidation(t *testing.T) {
	t.Parallel()
	_, err := convert.CreateCommand(&tripv1.CreateTripRequest{})
	if err == nil {
		t.Fatal("expected validation error")
	}
	_, err = convert.CreateCommand(&tripv1.CreateTripRequest{
		UserId:     "not-a-uuid",
		DriverId:   uuid.NewString(),
		StartPoint: &tripv1.Coordinates{Latitude: 1, Longitude: 2},
		EndPoint:   &tripv1.Coordinates{Latitude: 3, Longitude: 4},
	})
	if err == nil {
		t.Fatal("expected uuid error")
	}
	_, err = convert.CreateCommand(&tripv1.CreateTripRequest{
		UserId:   uuid.NewString(),
		DriverId: uuid.NewString(),
		Price:    10,
	})
	if err == nil {
		t.Fatal("expected missing coordinates")
	}
}

func TestAddPositionCommand(t *testing.T) {
	t.Parallel()
	tripID := uuid.New()
	at := time.Date(2026, 9, 1, 10, 5, 0, 0, time.UTC)
	cmd, err := convert.AddPositionCommand(&tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		RecordedAt:  timestamppb.New(at),
	})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.TripID != tripID || cmd.Latitude != 59.9 {
		t.Fatalf("cmd = %+v", cmd)
	}
	if !cmd.RecordedAt.Equal(at) {
		t.Fatalf("recorded_at = %v", cmd.RecordedAt)
	}
	_, err = convert.AddPositionCommand(&tripv1.AddPositionRequest{TripId: tripID.String()})
	if err == nil {
		t.Fatal("expected missing coordinates")
	}
}

func TestFilterPositions(t *testing.T) {
	t.Parallel()
	tripID := uuid.New()
	t1 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Minute)
	t3 := t1.Add(2 * time.Minute)
	items := []domain.Position{
		{ID: 1, TripID: tripID, RecordedAt: t1},
		{ID: 2, TripID: tripID, RecordedAt: t2},
		{ID: 3, TripID: tripID, RecordedAt: t3},
	}
	from := timestamppb.New(t2)
	to := timestamppb.New(t2)
	got := convert.FilterPositions(items, from, to, 0)
	if len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("got %+v", got)
	}
	got = convert.FilterPositions(items, nil, nil, 2)
	if len(got) != 2 {
		t.Fatalf("limit got %+v", got)
	}
}

func TestPositionProto(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 1, 10, 5, 0, 0, time.UTC)
	proto := convert.Position(domain.Position{
		ID:         7,
		TripID:     uuid.MustParse("1f0a9c62-4a1c-4f2e-9d33-2a4bb0f0b111"),
		Latitude:   1,
		Longitude:  2,
		RecordedAt: at,
	})
	if proto.GetId() != 7 || proto.GetCoordinates().GetLatitude() != 1 {
		t.Fatalf("got %+v", proto)
	}
	if convert.Status(domain.StatusActive) != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Fatal("active status")
	}
	if convert.Status("nope") != tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED {
		t.Fatal("unspecified status")
	}
}
