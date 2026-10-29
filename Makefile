.PHONY: all build cross-compile test clean install desktop

BINARY_NAME=zothnet
BROWSER_NAME=zothnet-desktop
SRC_DIR=./cmd/zothnet
BROWSER_SRC=./cmd/zothnet-browser
BIN_DIR=./bin

all: test build desktop cross-compile

test:
	@echo "==> Running cryptographic and onion routing tests..."
	go test -v ./pkg/...

build:
	@echo "==> Building native daemon binary for host ($(shell uname -s) $(shell uname -m))..."
	@mkdir -p $(BIN_DIR)
	go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME) $(SRC_DIR)
	@echo "--> Built $(BIN_DIR)/$(BINARY_NAME)"

desktop:
	@echo "==> Building native desktop Chromium browser launcher..."
	@mkdir -p $(BIN_DIR)
	go build -ldflags="-s -w" -o $(BIN_DIR)/$(BROWSER_NAME) $(BROWSER_SRC)
	@chmod +x $(BIN_DIR)/zothnet-browser || true
	@echo "--> Built $(BIN_DIR)/$(BROWSER_NAME)"

cross-compile:
	@echo "==> Cross-compiling ZothNet Daemons & Standalone Desktop Browsers..."
	@mkdir -p $(BIN_DIR)
	
	# Daemons:
	# 1. Linux x86_64
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME)-linux-amd64 $(SRC_DIR)
	# 2. Android / Linux ARM64
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME)-android-arm64 $(SRC_DIR)
	# 3. Android / Linux ARMv7
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BINARY_NAME)-android-armv7 $(SRC_DIR)

	# Standalone Desktop Browsers:
	# 4. Windows x86_64 (.exe)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BROWSER_NAME)-windows.exe $(BROWSER_SRC)
	# 5. macOS Apple Silicon (arm64)
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BROWSER_NAME)-darwin-arm64 $(BROWSER_SRC)
	# 6. macOS Intel (amd64)
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o $(BIN_DIR)/$(BROWSER_NAME)-darwin-amd64 $(BROWSER_SRC)

	@echo "==> All target binaries compiled successfully in $(BIN_DIR)/:"
	@ls -lh $(BIN_DIR)

install: build desktop
	@echo "==> Installing binaries to ~/.local/bin..."
	@mkdir -p $(HOME)/.local/bin
	cp $(BIN_DIR)/$(BINARY_NAME) $(HOME)/.local/bin/$(BINARY_NAME)
	cp $(BIN_DIR)/$(BROWSER_NAME) $(HOME)/.local/bin/$(BROWSER_NAME)
	cp $(BIN_DIR)/zothnet-browser $(HOME)/.local/bin/zothnet-browser
	@echo "--> Installed $(BINARY_NAME), $(BROWSER_NAME), and zothnet-browser to $(HOME)/.local/bin"

clean:
	rm -rf $(BIN_DIR)
