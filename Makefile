.PHONY: ui build generate lint test test-go test-ui test-e2e

GOLANGCI_LINT ?= $(shell command -v golangci-lint || echo $(HOME)/go/bin/golangci-lint)
SQLC ?= $(shell command -v sqlc || echo $(HOME)/go/bin/sqlc)

generate:
	$(SQLC) generate

ui:
	npm --prefix ui/web-client run build

build: ui
	go build ./...

lint:
	$(GOLANGCI_LINT) run

test-go:
	go test -count=1 -race ./...
	go vet ./...

test-ui:
	npm --prefix ui/web-client test

test-e2e: ui
	npm --prefix e2e test

test: test-go test-ui test-e2e
