.PHONY: all build cross-compile test clean install

BINARY_NAME=zothnet
SRC_DIR=./cmd/zothnet
BIN_DIR=./bin

all: test build cross-compile

test:
	@echo "==> Running cryptographic and onion routing tests..."
	go test -v ./pkg/...

build:
	@echo "==> Building native binary for host ($(shell uname -s) $(shell uname -m))..."
	@mkdir -p $(BIN_DIR)
	go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME) $(SRC_DIR)
	@echo "--> Built $(BIN_DIR)/$(BINARY_NAME)"

cross-compile:
	@echo "==> Cross-compiling for Laptop and Phones..."
	@mkdir -p $(BIN_DIR)
	
	# 1. Linux x86_64 (Laptop)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME)-linux-amd64 $(SRC_DIR)
	
	# 2. Android / Linux ARM64 (Phones - Termux / ZothTermux / Pixel / Samsung)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME)-android-arm64 $(SRC_DIR)
	
	# 3. Android / Linux ARMv7 (Older 32-bit Phones)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME)-android-armv7 $(SRC_DIR)

	@echo "==> All target binaries compiled successfully in $(BIN_DIR)/:"
	@ls -lh $(BIN_DIR)

install: build
	@echo "==> Installing $(BINARY_NAME) to ~/.local/bin..."
	@mkdir -p $(HOME)/.local/bin
	cp $(BIN_DIR)/$(BINARY_NAME) $(HOME)/.local/bin/$(BINARY_NAME)
	@echo "--> Installed to $(HOME)/.local/bin/$(BINARY_NAME)"

clean:
	rm -rf $(BIN_DIR)
