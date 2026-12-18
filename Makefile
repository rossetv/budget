.PHONY: check test build dev

check:
	@test -z "$$(gofmt -l .)" || { echo "run gofmt on:"; gofmt -l .; exit 1; }
	go vet ./...
	golangci-lint run ./...
	@if [ -f .gitleaks.toml ]; then gitleaks git --config .gitleaks.toml --redact --no-banner .; fi
	go test -p 4 ./...

test:
	go test -p 4 ./...

build:
	CGO_ENABLED=0 go build -trimpath -o bin/budget ./cmd/budget

dev:
	go run ./cmd/dev
