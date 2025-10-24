# =========================
# Common
# =========================
SHELL := bash
.DEFAULT_GOAL := help

# Overridable
APP_CLI            ?= ssh-sync
APP_DESKTOP        ?= ssh-sync-desktop
GO                 ?= go

# Derived version info
VERSION            ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT             ?= $(shell git rev-parse --short=8 HEAD 2>/dev/null || echo unknown)
DATE               ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# ldflags for CLI buildinfo
LDFLAGS_CLI := -X github.com/DragonSecurity/ssh-sync-go/internal/buildinfo.Version=$(VERSION) \
               -X github.com/DragonSecurity/ssh-sync-go/internal/buildinfo.Commit=$(COMMIT) \
               -X github.com/DragonSecurity/ssh-sync-go/internal/buildinfo.Date=$(DATE)

# Output directories
BIN_DIR := build/bin
DIST_DIR := dist

# OS/Arch matrices (override as needed)
LINUX_ARCHS   ?= amd64 arm64
DARWIN_ARCHS  ?= amd64 arm64
WINDOWS_ARCHS ?= amd64

# Detect host OS for a few guarded targets
UNAME_S := $(shell uname -s)

# =========================
# Help
# =========================
.PHONY: help
help:
	@echo "Targets:"
	@echo "  cli                - build CLI for host (stamped version)"
	@echo "  cli-all            - build CLI for Linux/macOS/Windows matrices into dist/"
	@echo "  cli-test           - run basic 'version' sanity check on host build"
	@echo "  desktop-dev        - run Wails dev (v2) with webkit2_41 tag"
	@echo "  desktop-linux      - build desktop for linux/amd64 (pkg to dist/)"
	@echo "  desktop-macos      - build desktop for macOS universal (mac only, pkg to dist/)"
	@echo "  desktop-windows    - build desktop for windows/amd64 (zip to dist/)"
	@echo "  clean              - remove build/ and dist/"

# =========================
# CLI (Cobra) builds
# =========================

.PHONY: cli
cli: $(BIN_DIR)/$(APP_CLI)
$(BIN_DIR)/$(APP_CLI): ## Build CLI for host OS/Arch
	@mkdir -p $(BIN_DIR)
	$(GO) build -trimpath -ldflags '$(LDFLAGS_CLI)' -o $@ ./cmd/$(APP_CLI)

.PHONY: cli-test
cli-test: cli ## Run a quick local test of the CLI build
	@echo "==> $(BIN_DIR)/$(APP_CLI) version"
	@$(BIN_DIR)/$(APP_CLI) version || true
	@echo "==> $(BIN_DIR)/$(APP_CLI) version --json"
	@$(BIN_DIR)/$(APP_CLI) version --json || true
	@echo "==> $(BIN_DIR)/$(APP_CLI) version --short"
	@$(BIN_DIR)/$(APP_CLI) version --short || true

# Matrix builds into dist/
.PHONY: cli-all
cli-all: clean-dists cli-linux cli-darwin cli-windows
	@echo "CLI artifacts in $(DIST_DIR)/"

.PHONY: cli-linux
cli-linux: ## Build CLI for Linux architectures
	@mkdir -p $(DIST_DIR)
	@for arch in $(LINUX_ARCHS); do \
	  echo "==> linux/$$arch"; \
	  GOOS=linux GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS_CLI)' -o $(APP_CLI) ./cmd/$(APP_CLI); \
	  tar czf $(DIST_DIR)/$(APP_CLI)_linux_$$arch.tar.gz $(APP_CLI); \
	  sha256sum $(APP_CLI) $(DIST_DIR)/$(APP_CLI)_linux_$$arch.tar.gz > $(DIST_DIR)/$(APP_CLI)_linux_$$arch.SHA256.txt; \
	  rm -f $(APP_CLI); \
	done

.PHONY: cli-darwin
cli-darwin: ## Build CLI for macOS architectures (run on macOS)
	@mkdir -p $(DIST_DIR)
	@if [ "$(UNAME_S)" != "Darwin" ]; then echo "Skip: not on macOS"; exit 0; fi
	@for arch in $(DARWIN_ARCHS); do \
	  echo "==> darwin/$$arch"; \
	  GOOS=darwin GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS_CLI)' -o $(APP_CLI) ./cmd/$(APP_CLI); \
	  tar czf $(DIST_DIR)/$(APP_CLI)_darwin_$$arch.tar.gz $(APP_CLI); \
	  shasum -a 256 $(APP_CLI) $(DIST_DIR)/$(APP_CLI)_darwin_$$arch.tar.gz > $(DIST_DIR)/$(APP_CLI)_darwin_$$arch.SHA256.txt; \
	  rm -f $(APP_CLI); \
	done

.PHONY: cli-windows
cli-windows: ## Build CLI for Windows architectures (run on Windows)
	@mkdir -p $(DIST_DIR)
	@if [ "$(OS)" != "Windows_NT" ]; then echo "Tip: best run on Windows for CGO-less CLIs"; fi
	@for arch in $(WINDOWS_ARCHS); do \
	  echo "==> windows/$$arch"; \
	  GOOS=windows GOARCH=$$arch $(GO) build -trimpath -ldflags '$(LDFLAGS_CLI)' -o $(APP_CLI).exe ./cmd/$(APP_CLI); \
	  zip -9 $(DIST_DIR)/$(APP_CLI)_windows_$$arch.zip $(APP_CLI).exe >/dev/null; \
	  if command -v certutil >/dev/null 2>&1; then \
	    certutil -hashfile $(APP_CLI).exe SHA256 > $(DIST_DIR)/$(APP_CLI)_windows_$$arch.SHA256.txt; \
	    certutil -hashfile $(DIST_DIR)/$(APP_CLI)_windows_$$arch.zip SHA256 >> $(DIST_DIR)/$(APP_CLI)_windows_$$arch.SHA256.txt; \
	  else \
	    sha256sum $(APP_CLI).exe $(DIST_DIR)/$(APP_CLI)_windows_$$arch.zip > $(DIST_DIR)/$(APP_CLI)_windows_$$arch.SHA256.txt || true; \
	  fi; \
	  rm -f $(APP_CLI).exe; \
	done

# =========================
# Desktop (Wails v2) builds
# =========================
# Requires: webkit2gtk 4.1 on Linux, run with -tags webkit2_41
WAILS ?= wails
WEBKIT_TAG ?= webkit2_41

.PHONY: desktop-dev
desktop-dev: ## Run Wails dev server with WebKit 4.1 tag
	$(WAILS) dev -tags $(WEBKIT_TAG)

.PHONY: desktop-linux
desktop-linux: ## Build desktop for linux/amd64 (packages to dist/)
	$(WAILS) build -platform linux/amd64 -tags $(WEBKIT_TAG)
	@mkdir -p $(DIST_DIR)
	@cd build/bin && \
	  BIN="$(APP_DESKTOP)-linux-amd64"; \
	  if [ ! -f "$$BIN" ]; then BIN=$$(ls -1 | grep -E 'linux|amd64|$(APP_DESKTOP)' | head -n1); fi; \
	  echo "Using binary: $$BIN"; \
	  tar czf "$(PWD)/$(DIST_DIR)/$${BIN}.tar.gz" "$$BIN"; \
	  sha256sum "$$BIN" "$(PWD)/$(DIST_DIR)/$${BIN}.tar.gz" > "$(PWD)/$(DIST_DIR)/$${BIN}.SHA256.txt"

.PHONY: desktop-macos
desktop-macos: ## Build desktop for macOS universal (run on macOS)
	@if [ "$(UNAME_S)" != "Darwin" ]; then echo "Skip: not on macOS"; exit 0; fi
	$(WAILS) build -platform darwin/universal
	@mkdir -p $(DIST_DIR)
	@cd build/bin && \
	  APP_DIR="$$(ls -d *.app | head -n1)"; \
	  if [ -z "$$APP_DIR" ]; then echo "No .app bundle found"; exit 1; fi; \
	  APP_NAME="$${APP_DIR%.app}"; \
	  ZIP_NAME="$${APP_NAME}-$(VERSION).zip"; \
	  DMG_NAME="$${APP_NAME}-$(VERSION).dmg"; \
	  /usr/bin/ditto -ck --sequesterRsrc --keepParent "$$APP_DIR" "$$ZIP_NAME"; \
	  STAGE_DIR="$${APP_NAME}-stage"; rm -rf "$$STAGE_DIR"; mkdir -p "$$STAGE_DIR"; \
	  cp -R "$$APP_DIR" "$$STAGE_DIR/"; ln -s /Applications "$$STAGE_DIR/Applications" || true; \
	  hdiutil create -volname "$$APP_NAME" -srcfolder "$$STAGE_DIR" -ov -format UDZO "$$DMG_NAME"; \
	  rm -rf "$$STAGE_DIR"; \
	  shasum -a 256 "$$ZIP_NAME" "$$DMG_NAME" > "$(PWD)/$(DIST_DIR)/$${APP_NAME}-macos.SHA256.txt"; \
	  cp -R "$$APP_DIR" "$(PWD)/$(DIST_DIR)/" && mv "$$ZIP_NAME" "$$DMG_NAME" "$(PWD)/$(DIST_DIR)/"

.PHONY: desktop-windows
desktop-windows: ## Build desktop for windows/amd64 (run on Windows)
	@if [ "$(OS)" != "Windows_NT" ]; then echo "Tip: run on Windows for packaging"; fi
	$(WAILS) build -platform windows/amd64
	@mkdir -p $(DIST_DIR)
	@powershell -NoProfile -Command "\
	  Set-StrictMode -Version Latest; \
	  cd build/bin; \
	  \$exe = Get-ChildItem -Filter '*.exe' | Select-Object -First 1; \
	  if (-not \$exe) { Write-Error 'No .exe found'; exit 1 }; \
	  \$zip = Join-Path '..\..' 'dist' ([System.IO.Path]::GetFileNameWithoutExtension(\$exe.Name) + '.zip'); \
	  Compress-Archive -Path \$exe.FullName -DestinationPath \$zip -Force; \
	  \$sum = Join-Path '..\..' 'dist' ([System.IO.Path]::GetFileNameWithoutExtension(\$exe.Name) + '.SHA256.txt'); \
	  (Get-FileHash -Algorithm SHA256 \$exe.FullName).Hash + '  ' + \$exe.Name | Out-File -Encoding ascii \$sum; \
	  (Get-FileHash -Algorithm SHA256 \$zip).Hash + '  ' + ([System.IO.Path]::GetFileName(\$zip)) | Out-File -Encoding ascii -Append \$sum; \
	"

# =========================
# Housekeeping
# =========================
.PHONY: clean clean-dists
clean:
	rm -rf $(BIN_DIR) $(DIST_DIR)
clean-dists:
	rm -rf $(DIST_DIR)
