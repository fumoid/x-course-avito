package convert

import (
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	tripv1 "github.com/fumoid/x-course-avito/internal/generated/trip/v1"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
	createposuc "github.com/fumoid/x-course-avito/internal/usecase/trip/position/create"
)

func Trip(t domain.Trip) *tripv1.Trip {
	return &tripv1.Trip{
		Id:             t.ID.String(),
		UserId:         t.UserID.String(),
		DriverId:       t.DriverID.String(),
		StartPoint:     Coordinates(t.StartLat, t.StartLon),
		EndPoint:       Coordinates(t.EndLat, t.EndLon),
		Price:          t.Price,
		Status:         Status(t.Status),
		StartedAt:      Timestamp(t.StartedAt),
		FinishedAt:     TimestampPtr(t.FinishedAt),
		LastPositionAt: TimestampPtr(t.LastPositionAt),
	}
}

func Position(p domain.Position) *tripv1.Position {
	return &tripv1.Position{
		Id:          p.ID,
		TripId:      p.TripID.String(),
		Coordinates: Coordinates(p.Latitude, p.Longitude),
		RecordedAt:  Timestamp(p.RecordedAt),
	}
}

func Positions(items []domain.Position) []*tripv1.Position {
	out := make([]*tripv1.Position, 0, len(items))
	for _, item := range items {
		out = append(out, Position(item))
	}
	return out
}

func Coordinates(lat, lon float64) *tripv1.Coordinates {
	return &tripv1.Coordinates{Latitude: lat, Longitude: lon}
}

func Status(status domain.Status) tripv1.TripStatus {
	switch status {
	case domain.StatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case domain.StatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func Timestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t.UTC())
}

func TimestampPtr(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return Timestamp(*t)
}

func Time(ts *timestamppb.Timestamp) time.Time {
	if ts == nil {
		return time.Time{}
	}
	return ts.AsTime().UTC()
}

func UUID(field, raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.Nil, domain.NewValidationError(field, "required field is missing")
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, domain.NewValidationError(field, "must be a UUID")
	}
	if id == uuid.Nil {
		return uuid.Nil, domain.NewValidationError(field, "must be a non-zero UUID")
	}
	return id, nil
}

func CreateCommand(req *tripv1.CreateTripRequest) (createuc.Command, error) {
	if req == nil {
		return createuc.Command{}, domain.NewValidationError("request", "required field is missing")
	}
	userID, err := UUID("user_id", req.GetUserId())
	if err != nil {
		return createuc.Command{}, err
	}
	driverID, err := UUID("driver_id", req.GetDriverId())
	if err != nil {
		return createuc.Command{}, err
	}
	start, err := requireCoordinates("start_point", req.GetStartPoint())
	if err != nil {
		return createuc.Command{}, err
	}
	end, err := requireCoordinates("end_point", req.GetEndPoint())
	if err != nil {
		return createuc.Command{}, err
	}
	return createuc.Command{
		UserID:   userID,
		DriverID: driverID,
		StartLat: start.GetLatitude(),
		StartLon: start.GetLongitude(),
		EndLat:   end.GetLatitude(),
		EndLon:   end.GetLongitude(),
		Price:    req.GetPrice(),
	}, nil
}

func AddPositionCommand(req *tripv1.AddPositionRequest) (createposuc.Command, error) {
	if req == nil {
		return createposuc.Command{}, domain.NewValidationError("request", "required field is missing")
	}
	tripID, err := UUID("trip_id", req.GetTripId())
	if err != nil {
		return createposuc.Command{}, err
	}
	coords, err := requireCoordinates("coordinates", req.GetCoordinates())
	if err != nil {
		return createposuc.Command{}, err
	}
	if req.GetRecordedAt() == nil {
		return createposuc.Command{}, domain.NewValidationError("recorded_at", "must be set")
	}
	return createposuc.Command{
		TripID:     tripID,
		Latitude:   coords.GetLatitude(),
		Longitude:  coords.GetLongitude(),
		RecordedAt: Time(req.GetRecordedAt()),
	}, nil
}

func FilterPositions(items []domain.Position, from, to *timestamppb.Timestamp, limit int32) []domain.Position {
	out := make([]domain.Position, 0, len(items))
	var fromTime, toTime time.Time
	if from != nil {
		fromTime = Time(from)
	}
	if to != nil {
		toTime = Time(to)
	}
	for _, item := range items {
		recorded := item.RecordedAt.UTC()
		if from != nil && recorded.Before(fromTime) {
			continue
		}
		if to != nil && recorded.After(toTime) {
			continue
		}
		out = append(out, item)
		if limit > 0 && len(out) >= int(limit) {
			break
		}
	}
	return out
}

func requireCoordinates(field string, coords *tripv1.Coordinates) (*tripv1.Coordinates, error) {
	if coords == nil {
		return nil, domain.NewValidationError(field, "required field is missing")
	}
	return coords, nil
}
