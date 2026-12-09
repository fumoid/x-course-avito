package tripcommands

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
	createuc "github.com/fumoid/x-course-avito/internal/usecase/trip/create"
)

type pointDTO struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type commandDTO struct {
	CommandID  string    `json:"command_id"`
	UserID     string    `json:"user_id"`
	DriverID   string    `json:"driver_id"`
	StartPoint *pointDTO `json:"start_point"`
	EndPoint   *pointDTO `json:"end_point"`
	Price      *int64    `json:"price"`
	IssuedAt   string    `json:"issued_at"`
}

type Command struct {
	CommandID uuid.UUID
	Create    createuc.Command
	IssuedAt  time.Time
}

func ParseCommand(raw []byte) (Command, error) {
	if len(raw) == 0 {
		return Command{}, fmt.Errorf("empty command payload")
	}
	var dto commandDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		return Command{}, fmt.Errorf("decode command json: %w", err)
	}
	return dto.toCommand()
}

func (dto commandDTO) toCommand() (Command, error) {
	commandID, err := parseUUID("command_id", dto.CommandID)
	if err != nil {
		return Command{}, err
	}
	userID, err := parseUUID("user_id", dto.UserID)
	if err != nil {
		return Command{}, err
	}
	driverID, err := parseUUID("driver_id", dto.DriverID)
	if err != nil {
		return Command{}, err
	}
	startLat, startLon, err := parsePoint("start_point", dto.StartPoint)
	if err != nil {
		return Command{}, err
	}
	endLat, endLon, err := parsePoint("end_point", dto.EndPoint)
	if err != nil {
		return Command{}, err
	}
	if dto.Price == nil {
		return Command{}, domain.NewValidationError("price", "required field is missing")
	}
	issuedAt, err := parseIssuedAt(dto.IssuedAt)
	if err != nil {
		return Command{}, err
	}
	return Command{
		CommandID: commandID,
		Create: createuc.Command{
			UserID:   userID,
			DriverID: driverID,
			StartLat: startLat,
			StartLon: startLon,
			EndLat:   endLat,
			EndLon:   endLon,
			Price:    *dto.Price,
		},
		IssuedAt: issuedAt,
	}, nil
}

func parseUUID(field, raw string) (uuid.UUID, error) {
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

func parsePoint(field string, point *pointDTO) (float64, float64, error) {
	if point == nil {
		return 0, 0, domain.NewValidationError(field, "required field is missing")
	}
	if point.Latitude == nil {
		return 0, 0, domain.NewValidationError(field, "latitude is required")
	}
	if point.Longitude == nil {
		return 0, 0, domain.NewValidationError(field, "longitude is required")
	}
	return *point.Latitude, *point.Longitude, nil
}

func parseIssuedAt(raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, domain.NewValidationError("issued_at", "required field is missing")
	}
	ts, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, domain.NewValidationError("issued_at", "must be an RFC3339 timestamp")
	}
	return ts.UTC(), nil
}
