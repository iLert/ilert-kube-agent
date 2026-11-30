SERVICE_NAME := ilert-kube-agent
PROJECT_PACKAGE := github.com/iLert/ilert-kube-agent

# Release builds pass VERSION=<tag>; otherwise it is derived from git.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X $(PROJECT_PACKAGE).Version=$(VERSION)

GOVULNCHECK_VERSION := v1.10.0

.PHONY: build build-local clean run test lint vulncheck

build: clean
	env CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="$(LDFLAGS)" -o bin/$(SERVICE_NAME) ./cmd/

build-local: clean
	env CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/$(SERVICE_NAME) ./cmd/

clean:
	rm -rf ./bin

run:
	go run -ldflags="-X $(PROJECT_PACKAGE).Version=$(VERSION)" ./cmd/

test:
	go test -race ./...

# Needs golangci-lint v2 (CI uses v2.15.0): https://golangci-lint.run/docs/welcome/install/
lint:
	golangci-lint run

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...
