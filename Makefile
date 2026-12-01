build:
	go build ./...

test:
	go test ./... -race

vet:
	go vet ./...

cover:
	go test ./... -cover

coverage-gate:
	go run ./scripts/coverage-check
