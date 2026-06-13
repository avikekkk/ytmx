.PHONY: build run test

build:
	@set -a; [ ! -f .env ] || . ./.env; set +a; go build -buildvcs=false ./cmd/ytmx

run:
	@set -a; [ ! -f .env ] || . ./.env; set +a; go run -buildvcs=false ./cmd/ytmx

test:
	go test ./...
