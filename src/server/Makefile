GOPROXY ?= https://goproxy.cn,direct
export GOPROXY

.PHONY: run test build fmt vet

run:
	cd .. && cargo run -p lessononside-teacher

test:
	go test ./...

build:
	mkdir -p bin
	go build -o bin/losd ./cmd/losd

fmt:
	gofmt -w .

vet:
	go vet ./...
