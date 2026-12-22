BINARY_NAME    := linux_server_check
MODULE         := github.com/cuiwin/linux_server_check
GO             := go
GOFLAGS        := -trimpath
VERSION        ?= v1.0.0-$(shell date +%Y%m%d%H%M%S)
LDFLAGS        := -s -w -X github.com/cuiwin/linux_server_check/cmd.Version=$(VERSION)

.PHONY: all build clean test run vet fmt deps

all: fmt vet build

# Build the binary
build:
	$(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BINARY_NAME) .

# Cross-compile for common platforms
build-linux-amd64:
	GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BINARY_NAME)-linux-amd64 .

build-linux-arm64:
	GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BINARY_NAME)-linux-arm64 .

build-darwin-arm64:
	GOOS=darwin GOARCH=arm64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BINARY_NAME)-darwin-arm64 .

build-windows-amd64:
	GOOS=windows GOARCH=amd64 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BINARY_NAME)-windows-amd64.exe .

# Run the application
run:
	$(GO) run .

# Run tests
test:
	$(GO) test -v -race -cover ./...

# Run go vet
vet:
	$(GO) vet ./...

# Format code
fmt:
	$(GO) fmt ./...

# Download dependencies
deps:
	$(GO) mod download
	$(GO) mod tidy

# Clean build artifacts
clean:
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_NAME)-*
	rm -f *.pprof

# Install binary to GOPATH/bin
install:
	$(GO) install $(GOFLAGS) -ldflags "$(LDFLAGS)" .
