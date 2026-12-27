#!/usr/bin/env bash
# Manage a physically isolated workspace for the Windows/Linux desktop frontend
# (cmd/nju-connect-desktop + internal/desktopui) with ZERO protocol/cryptography
# code and ZERO main-repo git history, suitable for editing with Claude Code.
#
# Usage:
#   scripts/desktop-workspace.sh export [target_dir]   # default: ../nju-connect-desktop-ui
#   scripts/desktop-workspace.sh diff   [target_dir]
#   scripts/desktop-workspace.sh import [target_dir]
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEFAULT_TARGET="$(cd "$REPO_ROOT/.." && pwd)/nju-connect-desktop-ui"

usage() {
	cat >&2 <<'EOF'
Usage:
  scripts/desktop-workspace.sh export [target_dir]   Export isolated frontend-only Go workspace
  scripts/desktop-workspace.sh diff   [target_dir]   Show diff between main repo and workspace
  scripts/desktop-workspace.sh import [target_dir]   Sync frontend changes back to main repo

Default target_dir: ../nju-connect-desktop-ui (must be outside the main repository).
EOF
	exit 64
}

cmd="${1:-}"
target_arg="${2:-$DEFAULT_TARGET}"
[[ -n "$cmd" ]] || usage

resolve_target() {
	local raw="$1"
	local parent base
	parent="$(dirname "$raw")"
	base="$(basename "$raw")"
	mkdir -p "$parent"
	printf '%s/%s\n' "$(cd "$parent" && pwd)" "$base"
}

assert_outside_repo() {
	local target="$1"
	case "$target" in
	"$REPO_ROOT" | "$REPO_ROOT"/*)
		echo "error: target_dir ($target) must be OUTSIDE the main repository ($REPO_ROOT) so AI tools cannot walk up into protocol/crypto files or .git history." >&2
		exit 64
		;;
	esac
}

extract_go_version() {
	awk '$1 == "go" { print $2; exit }' "$REPO_ROOT/go.mod"
}

extract_sys_version() {
	awk '$1 == "golang.org/x/sys" { print $2; exit }' "$REPO_ROOT/go.mod"
}

cmd_export() {
	local target
	target="$(resolve_target "$target_arg")"
	assert_outside_repo "$target"

	local go_ver sys_ver
	go_ver="$(extract_go_version)"
	sys_ver="$(extract_sys_version)"
	[[ -n "$go_ver" && -n "$sys_ver" ]] || {
		echo "error: failed to parse go or golang.org/x/sys version from go.mod" >&2
		exit 1
	}

	mkdir -p "$target/cmd" "$target/internal" "$target/testdata" "$target/docs"

	rsync -a --delete "$REPO_ROOT/cmd/nju-connect-desktop/" "$target/cmd/nju-connect-desktop/"
	rsync -a --delete "$REPO_ROOT/internal/desktopui/" "$target/internal/desktopui/"
	rsync -a --delete "$REPO_ROOT/testdata/contract/" "$target/testdata/contract/"
	cp "$REPO_ROOT/docs/cli-contract.md" "$target/docs/cli-contract.md"
	if [[ -f "$REPO_ROOT/docs/desktop-ui-handoff.md" ]]; then
		cp "$REPO_ROOT/docs/desktop-ui-handoff.md" "$target/HANDOFF.md"
	fi

	cat >"$target/go.mod" <<EOF
module github.com/soundadam/nju-connect

go $go_ver

require golang.org/x/sys $sys_ver
EOF

	# Copy only golang.org/x/sys checksums so offline builds/tests work with zero extra modules.
	grep -E '^golang\.org/x/sys ' "$REPO_ROOT/go.sum" >"$target/go.sum" || true

	cat >"$target/Makefile" <<'EOF'
GO ?= go

.PHONY: demo test vet fmt build-windows build-linux

demo:
	$(GO) run ./cmd/nju-connect-desktop --demo --no-tray --port 18080

test:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...
	GOOS=windows $(GO) vet ./...
	GOOS=linux $(GO) vet ./...

fmt:
	gofmt -w $$(find cmd internal -type f -name '*.go' -print)

build-windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -ldflags "-s -w -H=windowsgui" -o bin/nju-connect-desktop.exe ./cmd/nju-connect-desktop

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -ldflags "-s -w" -o bin/nju-connect-desktop ./cmd/nju-connect-desktop
EOF

	cat >"$target/.gitignore" <<'EOF'
/bin/
*.exe
.DS_Store
EOF

	cat >"$target/CLAUDE.md" <<'EOF'
# nju-connect Desktop UI (Isolated Frontend Workspace)

This is a standalone frontend-only workspace for the Windows & Linux desktop UI (`nju-connect-desktop`).
It intentionally contains **only** the UI shell (`cmd/nju-connect-desktop`, `internal/desktopui`) and the CLI contract fixtures (`docs/cli-contract.md`, `testdata/contract/`).

## Architecture Rules
- `nju-connect-desktop` must compile with `CGO_ENABLED=0` for `windows/amd64`, `windows/arm64`, `linux/amd64`, and `linux/arm64`.
- All VPN actions go strictly through the `nju-connect` CLI child-process contract documented in `docs/cli-contract.md`.
- Never store passwords or one-time codes on disk, in URLs, in logs, or in HTTP responses.
- Keep loopback-only binding (`127.0.0.1`), `HttpOnly; SameSite=Strict` session cookies, CSRF headers, strict CSP (no `'unsafe-inline'`), and DNS-rebinding `Host`/`Origin` checks intact.
- Respect `state.catalog.backends` dynamically (default backend is `aTrust`; hide `EasyConnect` when not advertised in the catalog).

## Quick Commands
- Preview interactive demo UI in browser: `make demo` (then open the printed `control_panel:` URL; supports `?lang=zh|en&theme=light|dark`)
- Run unit tests: `make test`
- Cross-platform vet: `make vet`
- Cross-build Windows binary: `make build-windows`
EOF

	# Verify isolation: no forbidden protocol/crypto files or modules may exist.
	for forbidden in \
		"$target/internal/runtime" \
		"$target/internal/backend" \
		"$target/internal/core" \
		"$target/internal/sessiontoken"; do
		if [[ -e "$forbidden" ]]; then
			echo "error: isolation check failed; forbidden path exists: $forbidden" >&2
			exit 1
		fi
	done
	if grep -qE 'utls|gvisor|zju-connect' "$target/go.mod"; then
		echo "error: isolation check failed; forbidden module in go.mod" >&2
		exit 1
	fi

	# Initialize an independent local git repo (with zero main-repo history) if needed.
	if [[ ! -d "$target/.git" ]]; then
		(
			cd "$target"
			git init -q
			git add -A
			git commit -q -m "chore: initial isolated desktop UI workspace export"
		)
	fi

	echo "Exported isolated desktop UI workspace to: $target"
	echo "  - Run demo:   (cd \"$target\" && make demo)"
	echo "  - Run tests:  (cd \"$target\" && make test)"
	echo "  - Import back: scripts/desktop-workspace.sh import \"$target\""
}

cmd_diff() {
	local target
	target="$(resolve_target "$target_arg")"
	[[ -d "$target/internal/desktopui" && -d "$target/cmd/nju-connect-desktop" ]] || {
		echo "error: workspace not found at $target (run export first)" >&2
		exit 1
	}
	diff -ru "$REPO_ROOT/cmd/nju-connect-desktop" "$target/cmd/nju-connect-desktop" || true
	diff -ru "$REPO_ROOT/internal/desktopui" "$target/internal/desktopui" || true
}

cmd_import() {
	local target
	target="$(resolve_target "$target_arg")"
	assert_outside_repo "$target"
	[[ -d "$target/internal/desktopui" && -d "$target/cmd/nju-connect-desktop" ]] || {
		echo "error: workspace not found at $target" >&2
		exit 1
	}

	rsync -a --delete "$target/cmd/nju-connect-desktop/" "$REPO_ROOT/cmd/nju-connect-desktop/"
	rsync -a --delete "$target/internal/desktopui/" "$REPO_ROOT/internal/desktopui/"

	echo "Imported cmd/nju-connect-desktop and internal/desktopui from: $target"
	(cd "$REPO_ROOT" && go test ./cmd/nju-connect-desktop ./internal/desktopui)
}

case "$cmd" in
export) cmd_export ;;
diff) cmd_diff ;;
import) cmd_import ;;
*) usage ;;
esac
