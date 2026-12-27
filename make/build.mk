# Build, test, format, and cleanup targets.

EASYCONNECT ?= 0
GO_BUILD_TAGS := $(if $(filter 1 true yes,$(EASYCONNECT)),-tags easyconnect,)
DESKTOP_WORKSPACE ?= ../nju-connect-desktop-ui

.PHONY: build
build:
	mkdir -p $(dir $(BINARY))
	$(GO) build $(GO_BUILD_TAGS) -o $(BINARY) ./cmd/nju-connect
	@if [ -d ./cmd/nju-connect-desktop ]; then \
		CGO_ENABLED=0 $(GO) build -o $(dir $(BINARY))nju-connect-desktop ./cmd/nju-connect-desktop; \
	fi
	@if [ "$$(uname -s)" = "Darwin" ]; then \
		swift build --package-path macos -c release --product nju-connect-atrust-oauth-helper; \
		cp "$$(swift build --package-path macos -c release --show-bin-path)/nju-connect-atrust-oauth-helper" "$(dir $(BINARY))"; \
	fi

.PHONY: build-platforms
build-platforms:
	@mkdir -p $(dir $(BINARY))
	@set -eu; \
	for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 $(GO) build $(GO_BUILD_TAGS) -o $(BINARY)-$$os-$$arch ./cmd/nju-connect; \
	done; \
	if [ -d ./cmd/nju-connect-desktop ]; then \
		for platform in linux/amd64 linux/arm64 windows/amd64 windows/arm64; do \
			os=$${platform%/*}; arch=$${platform#*/}; \
			ext=""; ldflags="-s -w"; \
			if [ "$$os" = "windows" ]; then ext=".exe"; ldflags="-s -w -H=windowsgui"; fi; \
			GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 $(GO) build -ldflags "$$ldflags" -o $(dir $(BINARY))nju-connect-desktop-$$os-$$arch$$ext ./cmd/nju-connect-desktop; \
		done; \
	fi

.PHONY: test
test:
	$(GO) test $(GO_BUILD_TAGS) ./...

.PHONY: test-easyconnect
test-easyconnect:
	$(GO) test -tags easyconnect ./...

.PHONY: test-race
test-race:
	$(GO) test $(GO_BUILD_TAGS) -race ./...

.PHONY: vet
vet:
	$(GO) vet $(GO_BUILD_TAGS) ./...

.PHONY: bench
bench:
	$(GO) test -tags easyconnect ./internal/runtime ./internal/backend/easyconnect/session -run '^$$' -bench . -benchmem -benchtime=$(BENCHTIME) -count=$(BENCHCOUNT)

.PHONY: leak-check
leak-check:
	$(GO) test -tags easyconnect ./internal/runtime -run '^Test(NativeSessionOwnsAndJoinsCompleteRuntime|CohortJoinsPeerBeforeOpeningNextGeneration|OwnerWatchdogRenewsOnceAndJoinsAllWorkers|UserspaceRejectsInvalidInboundAndCloseUnblocksOutbound)$$' -count=$(LEAKCOUNT)

.PHONY: fmt
fmt:
	gofmt -w $$(find cmd internal -type f -name '*.go' -print)

.PHONY: fmt-check
fmt-check:
	@test -z "$$(gofmt -l $$(find cmd internal -type f -name '*.go' -print))"

.PHONY: desktop-workspace-export
desktop-workspace-export:
	./scripts/desktop-workspace.sh export "$(DESKTOP_WORKSPACE)"

.PHONY: desktop-workspace-diff
desktop-workspace-diff:
	./scripts/desktop-workspace.sh diff "$(DESKTOP_WORKSPACE)"

.PHONY: desktop-workspace-import
desktop-workspace-import:
	./scripts/desktop-workspace.sh import "$(DESKTOP_WORKSPACE)"

.PHONY: check
check: fmt-check test test-race vet test-easyconnect leak-check

.PHONY: clean
clean:
	$(GO) clean
	rm -f $(BINARY) $(BINARY)-* $(dir $(BINARY))nju-connect-desktop* $(dir $(BINARY))nju-connect-atrust-oauth-helper
	@echo "local .config/ state is preserved"
