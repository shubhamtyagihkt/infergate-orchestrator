.PHONY: build vet fmt test check
build:
	go build -o bin/orchestrator ./cmd/orchestrator
vet:
	go vet ./...
fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
test:
	go test -race -count=1 ./...
check: fmt vet build test

# Service level tests; see README.md for what they need.
.PHONY: slt
slt:
	cd slt && go test -count=1 ./...
