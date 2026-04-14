#!/bin/bash
set -e

# Cross-compile jce-lsp for all supported platforms
# Can run from anywhere — auto-detects jce-lsp root

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
VSCODE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
PROJECT_ROOT="$(cd "$VSCODE_DIR/.." && pwd)"

VERSION=${1:-$(cd "$PROJECT_ROOT" && git describe --tags --always 2>/dev/null || echo "dev")}
LDFLAGS="-s -w"
OUTPUT_DIR="$VSCODE_DIR/bin"

mkdir -p "$OUTPUT_DIR"

TARGETS=(
  "darwin/arm64:jce-lsp-darwin-arm64"
  "darwin/amd64:jce-lsp-darwin-amd64"
  "linux/amd64:jce-lsp-linux-amd64"
  "linux/arm64:jce-lsp-linux-arm64"
  "windows/amd64:jce-lsp-win-amd64.exe"
)

for target in "${TARGETS[@]}"; do
  IFS=':' read -r osarch binary <<< "$target"
  IFS='/' read -r goos goarch <<< "$osarch"

  echo "Building $binary (${goos}/${goarch})..."
  cd "$PROJECT_ROOT"
  CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -ldflags "$LDFLAGS" -o "${OUTPUT_DIR}/${binary}" .
done

echo ""
echo "All binaries built in ${OUTPUT_DIR}/"
ls -lh "$OUTPUT_DIR/"
