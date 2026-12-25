#!/usr/bin/env bash
#
# compile.sh  -  Cross-platform compile script for ee14play
#
# Builds native executables for:
#   - Windows (amd64)
#   - Linux   (amd64, arm64 [Raspberry Pi 4/5 64-bit], arm [Raspberry Pi 3])
#   - macOS   (amd64 [Intel], arm64 [Apple Silicon])
#
# Prerequisites:
#   - Go toolchain installed and on PATH (go 1.20+)
#
# Usage:
#   ./compile.sh                # uses the directory containing this script
#   ./compile.sh /path/to/project

set -euo pipefail

# ---- resolve project root ----------------------------------------------------
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="${1:-$SCRIPT_DIR/..}"
SOURCE="$PROJECT_ROOT"          # ee14play is a Go package (directory), not a single .go file
OUT_ROOT="$SCRIPT_DIR"

if [[ ! -d "$SOURCE" ]]; then
    echo "ERROR: Project root not found: $SOURCE" >&2
    exit 1
fi

if ! command -v go >/dev/null 2>&1; then
    echo "ERROR: Go is not installed or not on PATH." >&2
    exit 1
fi

# ---- create output directories ----------------------------------------------
mkdir -p "$OUT_ROOT/windows/amd64"
mkdir -p "$OUT_ROOT/linux/amd64"
mkdir -p "$OUT_ROOT/linux/arm64"
mkdir -p "$OUT_ROOT/linux/arm"
mkdir -p "$OUT_ROOT/macos/amd64"
mkdir -p "$OUT_ROOT/macos/arm64"

# ---- Windows ----------------------------------------------------------------
echo "[1/6] Building Windows amd64 ..."
( cd "$PROJECT_ROOT" && GOOS=windows GOARCH=amd64 go build -o "$OUT_ROOT/windows/amd64/ee14play.exe" . )

# ---- Linux ------------------------------------------------------------------
echo "[2/6] Building Linux amd64 ..."
( cd "$PROJECT_ROOT" && GOOS=linux GOARCH=amd64 go build -o "$OUT_ROOT/linux/amd64/ee14play" . )

echo "[3/6] Building Linux arm64 (Raspberry Pi 4/5 64-bit) ..."
( cd "$PROJECT_ROOT" && GOOS=linux GOARCH=arm64 go build -o "$OUT_ROOT/linux/arm64/ee14play" . )

echo "[4/6] Building Linux arm v7 (Raspberry Pi 3 32-bit) ..."
( cd "$PROJECT_ROOT" && GOOS=linux GOARCH=arm GOARM=7 go build -o "$OUT_ROOT/linux/arm/ee14play" . )

# ---- macOS ------------------------------------------------------------------
echo "[5/6] Building macOS amd64 (Intel) ..."
( cd "$PROJECT_ROOT" && GOOS=darwin GOARCH=amd64 go build -o "$OUT_ROOT/macos/amd64/ee14play" . )

echo "[6/6] Building macOS arm64 (Apple Silicon) ..."
( cd "$PROJECT_ROOT" && GOOS=darwin GOARCH=arm64 go build -o "$OUT_ROOT/macos/arm64/ee14play" . )

# ---- done -------------------------------------------------------------------
echo "[6/6] All builds complete."
echo
echo "Executables are in:"
echo "  $OUT_ROOT/windows/amd64/ee14play.exe"
echo "  $OUT_ROOT/linux/amd64/ee14play"
echo "  $OUT_ROOT/linux/arm64/ee14play   (Raspberry Pi 4/5 64-bit)"
echo "  $OUT_ROOT/linux/arm/ee14play      (Raspberry Pi 3 32-bit)"
echo "  $OUT_ROOT/macos/amd64/ee14play    (macOS Intel)"
echo "  $OUT_ROOT/macos/arm64/ee14play    (macOS Apple Silicon)"
