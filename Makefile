.PHONY: build run test bench lint golden docker-build docker-run fuzz

build:
	go build -trimpath -o bin/zplstudio ./cmd/zplstudio

run: build
	./bin/zplstudio serve

test:
	go test -race ./...

# Renders each example as /v1/render does, alone and on every core at once.
bench:
	go test ./internal/render -run '^$$' -bench Examples -benchmem

# Pinned to the same versions CI uses; `go run` fetches them on first use.
STATICCHECK = honnef.co/go/tools/cmd/staticcheck@2026.2.2
GOVULNCHECK = golang.org/x/vuln/cmd/govulncheck@v1.10.0

lint:
	@test -z "$$(gofmt -l $$(git ls-files '*.go'))" || (gofmt -l $$(git ls-files '*.go'); exit 1)
	go vet ./...
	go run $(STATICCHECK) ./...
	go run $(GOVULNCHECK) ./...

golden:
	go test ./... -update

docker-build:
	docker build -t zplstudio:local .

docker-run:
	docker run --rm -p 8080:8080 zplstudio:local

fuzz:
	go test ./internal/parser -run '^$$' -fuzz=FuzzParse -fuzztime=30s
	go test ./internal/render -run '^$$' -fuzz=FuzzRender -fuzztime=30s
