# JackFish Build Script
# Default output directory: bins/

BIN_DIR := bins
GO := go
GOFLAGS := -v

# Detect Windows and set exe extension
ifeq ($(OS),Windows_NT)
  EXE := .exe
  MKDIR := mkdir
else
  EXE :=
  MKDIR := mkdir -p
endif

# Platform settings
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

.PHONY: all clean build jackfish-cli jf llm-with-vos lark-ping-pong lark-with-agent-vos voshell examples help

# Default target
all: build

# Create bins directory
$(BIN_DIR):
	@$(MKDIR) $(BIN_DIR)

# Build jackfish-cli for current platform
jackfish-cli: $(BIN_DIR)
	@echo "Building jackfish-cli..."
	@$(GO) build $(GOFLAGS) -o $(BIN_DIR)/jackfish-cli$(EXE) ./apps/jackfish-cli/main.go
	@echo "Built $(BIN_DIR)/jackfish-cli$(EXE)"

# Build jf (JF 常驻程序)
jf: $(BIN_DIR)
	@echo "Building jf..."
	@$(GO) build $(GOFLAGS) -o $(BIN_DIR)/jf$(EXE) ./apps/jf
	@echo "Built $(BIN_DIR)/jf$(EXE)"

# Build all
build: jackfish-cli jf examples

# Build llm-with-vos example
llm-with-vos: $(BIN_DIR)
	@echo "Building llm-with-vos example..."
	@$(GO) build $(GOFLAGS) -o $(BIN_DIR)/llm-with-vos$(EXE) ./examples/llm-with-vos/main.go
	@echo "Built $(BIN_DIR)/llm-with-vos$(EXE)"

# Build lark-ping-pong example
lark-ping-pong: $(BIN_DIR)
	@echo "Building lark-ping-pong example..."
	@$(GO) build $(GOFLAGS) -o $(BIN_DIR)/lark-ping-pong$(EXE) ./examples/lark-ping-pong/main.go
	@echo "Built $(BIN_DIR)/lark-ping-pong$(EXE)"

# Build lark-with-agent-vos example
lark-with-agent-vos: $(BIN_DIR)
	@echo "Building lark-with-agent-vos example..."
	@$(GO) build $(GOFLAGS) -o $(BIN_DIR)/lark-with-agent-vos$(EXE) ./examples/lark-with-agent-vos/main.go
	@echo "Built $(BIN_DIR)/lark-with-agent-vos$(EXE)"

# Build all examples
examples: llm-with-vos lark-ping-pong lark-with-agent-vos

# Build for multiple platforms
build-all: $(BIN_DIR)
	@echo "Building for multiple platforms..."
	@$(foreach PLATFORM,$(PLATFORMS),\
		GOOS=$(word 1,$(subst /, ,$(PLATFORM))) \
		GOARCH=$(word 2,$(subst /, ,$(PLATFORM))) \
		$(GO) build $(GOFLAGS) -o $(BIN_DIR)/jackfish-cli-$(word 1,$(subst /, ,$(PLATFORM)))-$(word 2,$(subst /, ,$(PLATFORM))) \
			./apps/jackfish-cli/main.go ;\
	)
	@echo "Built binaries for $(PLATFORMS)"

# Clean build artifacts
clean:
	@echo "Cleaning..."
	@rm -rf $(BIN_DIR)
	@echo "Cleaned $(BIN_DIR)/"

# Run jackfish-cli
run: jackfish-cli
	@$(BIN_DIR)/jackfish-cli$(EXE) $(ARGS)

# Run jf (JF 常驻程序)
run-jf: jf
	@$(BIN_DIR)/jf$(EXE) $(JF_ARGS)

# Install to GOPATH/bin
install:
	@echo "Installing jackfish-cli..."
	@$(GO) build $(GOFLAGS) -o $(GOPATH)/bin/jackfish-cli$(EXE) ./apps/jackfish-cli/main.go
	@echo "Installed to $(GOPATH)/bin/jackfish-cli$(EXE)"

# Show help
help:
	@echo "JackFish Build Script"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  all                 - Build all (default)"
	@echo "  build               - Build jackfish-cli, jf and examples for current platform"
	@echo "  jackfish-cli        - Build jackfish-cli"
	@echo "  jf                 - Build jf (JF 常驻程序)"
	@echo "  examples            - Build all examples"
	@echo "  llm-with-vos        - Build llm-with-vos example"
	@echo "  lark-ping-pong      - Build lark-ping-pong example"
	@echo "  lark-with-agent-vos - Build lark-with-agent-vos example"
	@echo "  build-all           - Build for multiple platforms"
	@echo "  clean               - Remove build artifacts"
	@echo "  run                 - Build and run jackfish-cli (use ARGS='...' for args)"
	@echo "  run-jf             - Build and run jf (use JF_ARGS='...' for args)"
	@echo "  install             - Install to GOPATH/bin"
	@echo "  help                - Show this help message"
	@echo ""
	@echo "Examples:"
	@echo "  make build"
	@echo "  make run ARGS='-i'"
	@echo "  make jf"
	@echo "  make run-jf JF_ARGS='--config ./jf.json'"
	@echo "  make llm-with-vos"
	@echo "  make lark-ping-pong"
	@echo "  make lark-with-agent-vos"
	@echo "  make build-all"
