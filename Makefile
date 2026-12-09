.PHONY: build test lint

build:
	CGO_ENABLED=0 go build -trimpath -o swarmtail ./cmd/swarmtail

test:
	go test -race ./...

lint:
	gofmt -l .
	go vet ./...
