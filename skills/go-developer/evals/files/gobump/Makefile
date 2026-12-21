BINARY := octoperf-cli
GO_VERSION := 1.23

.PHONY: build lint test tidy

build:
	@echo "Building $(BINARY)..."
	@go build -o bin/$(BINARY) ./cmd/$(BINARY)

lint:
	@echo "Running linter..."
	@golangci-lint run

test:
	@echo "Running tests..."
	@go test -cover ./...

tidy:
	@go mod tidy
	@cd tools && go mod tidy

image:
	@docker build --build-arg GO_VERSION=$(GO_VERSION) -t $(BINARY):dev .
