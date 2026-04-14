#!/bin/bash
set -e

# Package platform-specific .vsix files
# Can run from anywhere — auto-detects paths

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
VSCODE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$VSCODE_DIR"

# Step 1: Build all platform binaries
echo "=== Building binaries ==="
"$SCRIPT_DIR/build.sh"

# Step 2: Compile TypeScript
echo ""
echo "=== Compiling TypeScript ==="
npm run compile

# Step 3: Backup all binaries to a temp dir
TMPBIN=$(mktemp -d)
cp bin/jce-lsp-* "$TMPBIN/"

PLATFORMS=(
  "darwin-arm64:jce-lsp-darwin-arm64"
  "darwin-x64:jce-lsp-darwin-amd64"
  "linux-x64:jce-lsp-linux-amd64"
  "linux-arm64:jce-lsp-linux-arm64"
  "win32-x64:jce-lsp-win-amd64.exe"
)

# Step 4: Package each platform
echo ""
echo "=== Packaging .vsix ==="
for entry in "${PLATFORMS[@]}"; do
  IFS=':' read -r target binary <<< "$entry"

  # Keep only the current platform binary in bin/
  rm -f bin/jce-lsp-*
  cp "$TMPBIN/${binary}" "bin/${binary}"

  echo "Packaging for ${target}..."
  npx vsce package --target "$target" --no-git-tag-version --allow-missing-repository --skip-license
done

# Step 5: Restore all binaries
rm -f bin/jce-lsp-*
cp "$TMPBIN"/* bin/
rm -rf "$TMPBIN"

echo ""
echo "All .vsix packages created:"
ls -lh *.vsix
