.PHONY: tidy run build test docker

tidy:
	go mod tidy

run:
	go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

test:
	go test ./...

docker:
	docker build -t wabot .
