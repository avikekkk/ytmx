.PHONY: build run test

build:
	go build -buildvcs=false ./cmd/ytmx

run:
	go run -buildvcs=false ./cmd/ytmx

test:
	go test ./...
