.PHONY: all server client clean build-all

# Default target
all: build-all

# Build server
server:
	cd server && go build -o ../bin/remoose-server .

# Build client for current platform
client:
	cd client && go build -o ../bin/remoose-client .

# Build for all platforms
build-all: build-server-linux build-client-windows build-client-linux build-client-darwin

build-server-linux:
	cd server && GOOS=linux GOARCH=amd64 go build -o ../bin/remoose-server-linux-amd64 .

build-client-windows:
	cd client && GOOS=windows GOARCH=amd64 go build -o ../bin/remoose-client-windows-amd64.exe .

build-client-linux:
	cd client && GOOS=linux GOARCH=amd64 go build -o ../bin/remoose-client-linux-amd64 .

build-client-darwin:
	cd client && GOOS=darwin GOARCH=amd64 go build -o ../bin/remoose-client-darwin-amd64 .
	cd client && GOOS=darwin GOARCH=arm64 go build -o ../bin/remoose-client-darwin-arm64 .

# Clean build artifacts
clean:
	rm -rf bin/

# Install dependencies
deps:
	go mod download
	go mod tidy

# Run server locally (for testing)
run-server:
	go run ./server/main.go -port 8080

# Run client as controller
run-controller:
	go run ./client/... -server ws://localhost:8080/ws -room test -role controller -name "Primary"

# Run client as controlled
run-controlled:
	go run ./client/... -server ws://localhost:8080/ws -room test -role controlled -name "Work"
