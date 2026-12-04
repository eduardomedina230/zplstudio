.PHONY: build run test lint golden docker-build docker-run fuzz

build:
	go build -trimpath -o bin/zplstudio ./cmd/zplstudio

run: build
	./bin/zplstudio serve

test:
	go test -race ./...

lint:
	go vet ./...
	@if command -v staticcheck >/dev/null 2>&1; then staticcheck ./...; else echo "staticcheck not installed; skipped"; fi

golden:
	go test ./... -update

docker-build:
	docker build -t zplstudio:local .

docker-run:
	docker run --rm -p 8080:8080 zplstudio:local

fuzz:
	go test ./internal/parser -fuzz=FuzzParse -fuzztime=30s
