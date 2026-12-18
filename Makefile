.PHONY: check secrets test build dev browser rates hooks

# Everything the publishing job runs, and the formatting, vet and lint checks besides.
check: secrets
	@test -z "$$(gofmt -l .)" || { echo "run gofmt on:"; gofmt -l .; exit 1; }
	go vet ./...
	golangci-lint run ./...
	go test -p 4 ./...

secrets:
	scripts/hooks/scan

test:
	go test -p 4 ./...

build:
	CGO_ENABLED=0 go build -trimpath -o bin/budget ./cmd/budget

dev:
	go run ./cmd/dev

# Opens the app in a headless Chrome, at a phone's size and a computer's, light and dark. It skips
# without an installed Chrome.
browser:
	node test/browser/run.mjs

# Renews the packed exchange rates, by hand about every three months. It uses the network, so
# nothing automatic calls it.
rates:
	go run ./internal/rates/gen

# Installs the pre-push hook in this clone, unless a hook of that name is already there.
hooks:
	@hook="$$(git rev-parse --git-path hooks/pre-push)"; \
	if [ -e "$$hook" ] || [ -L "$$hook" ]; then \
		echo "$$hook exists; call $(CURDIR)/scripts/hooks/pre-push from it"; exit 1; \
	fi; \
	mkdir -p "$$(dirname "$$hook")" && ln -s "$(CURDIR)/scripts/hooks/pre-push" "$$hook" && echo "installed $$hook"
