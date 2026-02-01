# Build

.PHONY: build
build:
	@go build -o minishell .

# Testing Commands

.PHONY: tests
tests:
	go test -v -race -covermode=atomic -coverprofile=cover.out ./internal/...

.PHONY: clean-test
clean-test:
	go clean -testcache

# Code Quality Commands

.PHONY: lint
lint:
	golangci-lint run
