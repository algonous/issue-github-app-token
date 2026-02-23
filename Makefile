BINARY ?= issue-github-app-token
BIN_DIR ?= $(HOME)/bin
BUILD_DIR ?= build

.PHONY: all build test install clean

all: test build install

test:
	go test ./...

build:
	mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY) .

install: build
	mkdir -p $(BIN_DIR)
	install -m 0755 $(BUILD_DIR)/$(BINARY) $(BIN_DIR)/$(BINARY)

clean:
	rm -rf $(BUILD_DIR)
