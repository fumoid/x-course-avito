ifneq (,$(wildcard .env.example))
include .env.example
export
endif
ifneq (,$(wildcard .env))
include .env
export
endif

GOLANGCI_LINT_VERSION ?= v2.5.0
COVERPKG := ./internal/usecase/...,./internal/domain/...
PROTOC_VERSION ?= 29.3
PROTOC := $(CURDIR)/bin/protoc
PROTOC_GEN_GO := $(CURDIR)/bin/protoc-gen-go
PROTOC_GEN_GO_GRPC := $(CURDIR)/bin/protoc-gen-go-grpc
PROTOC_INCLUDE := $(CURDIR)/third_party/protobuf
PROTO_OUT := internal/generated
MODULE := github.com/fumoid/x-course-avito

.PHONY: generate generate-openapi generate-proto generate-mocks migrate migrate-down run test test-integration lint protoc-plugins

generate: generate-openapi generate-proto generate-mocks

generate-openapi:
	go tool oapi-codegen \
		-generate types,chi-server \
		-include-operation-ids createTrip,getTrip,finishTrip,createTripPosition,listTripPositions,health,ready \
		-package api \
		-o internal/generated/api.gen.go \
		contracts/openapi/trip-service.openapi.yaml

generate-proto: protoc-plugins
	$(PROTOC) \
		-I contracts/proto \
		-I $(PROTOC_INCLUDE) \
		--plugin=protoc-gen-go=$(PROTOC_GEN_GO) \
		--plugin=protoc-gen-go-grpc=$(PROTOC_GEN_GO_GRPC) \
		--go_out=$(PROTO_OUT) --go_opt=paths=source_relative \
		--go_opt=Mtrip/v1/trip_service.proto=$(MODULE)/internal/generated/trip/v1 \
		--go_opt=Mpush/v1/push.proto=$(MODULE)/internal/generated/push/v1 \
		--go-grpc_out=$(PROTO_OUT) --go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mtrip/v1/trip_service.proto=$(MODULE)/internal/generated/trip/v1 \
		--go-grpc_opt=Mpush/v1/push.proto=$(MODULE)/internal/generated/push/v1 \
		contracts/proto/trip/v1/trip_service.proto \
		contracts/proto/push/v1/push.proto

generate-mocks:
	go generate ./...

protoc-plugins: $(PROTOC) $(PROTOC_GEN_GO) $(PROTOC_GEN_GO_GRPC)

$(PROTOC_GEN_GO):
	mkdir -p $(dir $@)
	go build -o $@ google.golang.org/protobuf/cmd/protoc-gen-go

$(PROTOC_GEN_GO_GRPC):
	mkdir -p $(dir $@)
	go build -o $@ google.golang.org/grpc/cmd/protoc-gen-go-grpc

$(PROTOC):
	mkdir -p $(CURDIR)/bin $(PROTOC_INCLUDE)
	curl -fsSL -o /tmp/protoc-$(PROTOC_VERSION).zip \
		https://github.com/protocolbuffers/protobuf/releases/download/v$(PROTOC_VERSION)/protoc-$(PROTOC_VERSION)-linux-x86_64.zip
	unzip -o /tmp/protoc-$(PROTOC_VERSION).zip -d /tmp/protoc-$(PROTOC_VERSION)
	cp /tmp/protoc-$(PROTOC_VERSION)/bin/protoc $(PROTOC)
	rm -rf $(PROTOC_INCLUDE)/google
	cp -a /tmp/protoc-$(PROTOC_VERSION)/include/google $(PROTOC_INCLUDE)/google

migrate:
	go tool goose -dir ./migrations postgres "$(DATABASE_URL)" up

migrate-down:
	go tool goose -dir ./migrations postgres "$(DATABASE_URL)" down

run:
	go run ./cmd/trip-service

test:
	go test -race -count=1 -coverpkg=$(COVERPKG) -coverprofile=cover.out ./...
	@go tool cover -func=cover.out | awk '/^total:/{print "coverage (domain+usecase): " $$3}'

test-integration:
	go test -race -count=2 -tags=integration ./internal/repository/... ./internal/consumer/...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...
