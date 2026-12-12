default:
    @just --list

build:
    go build -o bin/ralph ./cmd/ralph

run:
    go run ./cmd/ralph

vet:
    go vet ./...

fmt:
    gofmt -l -w .

clean:
    rm -rf bin
