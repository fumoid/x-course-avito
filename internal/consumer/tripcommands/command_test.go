package tripcommands_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/fumoid/x-course-avito/internal/consumer/tripcommands"
	domain "github.com/fumoid/x-course-avito/internal/domain/trip"
)

func TestParseCommandSuccessIgnoresUnknownFields(t *testing.T) {
	t.Parallel()
	raw := []byte(`{
		"command_id":"3a7c1e55-2f90-4b6d-9a11-6d4e0f2b8c73",
		"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
		"driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
		"start_point":{"latitude":59.9398,"longitude":30.3146},
		"end_point":{"latitude":59.929,"longitude":30.3626},
		"price":1450,
		"issued_at":"2026-08-24T12:00:00Z",
		"extra":"ignored"
	}`)
	cmd, err := tripcommands.ParseCommand(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.CommandID != uuid.MustParse("3a7c1e55-2f90-4b6d-9a11-6d4e0f2b8c73") {
		t.Fatalf("id = %s", cmd.CommandID)
	}
	if cmd.Create.Price != 1450 {
		t.Fatalf("price = %d", cmd.Create.Price)
	}
}

func TestParseCommandValidation(t *testing.T) {
	t.Parallel()
	_, err := tripcommands.ParseCommand([]byte(`{"command_id":"nope"}`))
	var verr domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("got %v", err)
	}
}

func TestParseCommandMalformedJSON(t *testing.T) {
	t.Parallel()
	if _, err := tripcommands.ParseCommand([]byte("{")); err == nil {
		t.Fatal("expected error")
	}
}
