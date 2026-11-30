BINARY  := wtree
BUILD_DIR := build
VERSION_CMD := go run ./version/cmd
BUMP    ?= patch

INSTALL_DIR ?= /usr/local/bin
DEV_BUILD_OUTPUT ?= $(HOME)/.local/bin/$(BINARY)

.PHONY: build dev-build lint audit test clean release

build:
	mkdir -p $(BUILD_DIR)
	go build -ldflags "-X github.com/sfate/wtree/version.Value=$$($(VERSION_CMD) get)" -o $(BUILD_DIR)/$(BINARY) .

dev-build: build
	mkdir -p "$(dir $(DEV_BUILD_OUTPUT))"
	ln -sf "$(abspath $(BUILD_DIR)/$(BINARY))" "$(DEV_BUILD_OUTPUT)"

test:
	go test ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.4.0 run --allow-parallel-runners

audit:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

release:
	@set -e; \
	if [ -n "$$(git status --porcelain)" ]; then \
	  echo "Working tree is not clean. Commit or stash changes before releasing."; \
	  exit 1; \
	fi; \
	git fetch --tags; \
	LATEST_VERSION=$$(git describe --tags --abbrev=0 2>/dev/null || echo "v0.0.0"); \
	CURRENT_VERSION=$$($(VERSION_CMD) get); \
	if [ "$$CURRENT_VERSION" != "$$LATEST_VERSION" ]; then \
	  echo "VERSION ($$CURRENT_VERSION) does not match latest tag ($$LATEST_VERSION)."; \
	  exit 1; \
	fi; \
	NEW_VERSION=$$($(VERSION_CMD) bump $(BUMP)); \
	echo "Latest: $$LATEST_VERSION  →  Releasing: $$NEW_VERSION"; \
	$(VERSION_CMD) set "$$NEW_VERSION"; \
	git add version/VERSION; \
	git commit -m "chore(deps): bump to $$NEW_VERSION"; \
	git tag -a "$$NEW_VERSION" -m "chore(deps): bump to $$NEW_VERSION"; \
	git push origin HEAD; \
	git push origin "$$NEW_VERSION"; \
