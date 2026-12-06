.PHONY: help test lint test-integration build run clean

help:
	@echo "test             Run Go tests"
	@echo "lint             Check Go formatting and run go vet"
	@echo "test-integration Run Home Assistant integration tests (requires .venv)"
	@echo "build            Build the agent into dist/pc-agent"
	@echo "run              Run the agent from source"
	@echo "clean            Remove build output"

test:
	cd agent && go test ./...

lint:
	cd agent && test -z "$$(gofmt -l .)" && go vet ./...

test-integration:
	.venv/bin/ruff check custom_components tests
	.venv/bin/pytest -q

build:
	mkdir -p dist
	cd agent && go build -trimpath -o ../dist/pc-agent ./cmd/pc-agent

run:
	cd agent && go run ./cmd/pc-agent

clean:
	rm -rf dist
