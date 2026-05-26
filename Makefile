.PHONY: tidy test build run migrate-up migrate-down migrate-create

APP_NAME := vihi-admin-service

tidy:
	go mod tidy

test:
	go test ./...

build:
	go build -o bin/$(APP_NAME) ./cmd/server

run:
	go run ./cmd/server

migrate-up:
	migrate -path migrations -database "$$DATABASE_URL" up

migrate-down:
	migrate -path migrations -database "$$DATABASE_URL" down 1

migrate-create:
	migrate create -ext sql -dir migrations -seq $(NAME)
