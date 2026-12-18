.PHONY: build test run

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o specview ./cmd/specview

test:
	go vet ./...
	go test ./...
	node --test web/test/*.test.js

run:
	go run ./cmd/specview -dir $(or $(DIR),.)
