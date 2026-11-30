#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
target=${1:?usage: package-desktop-connector.sh darwin-arm64|darwin-x64 output.zip}
out=${2:?usage: package-desktop-connector.sh darwin-arm64|darwin-x64 output.zip}
case "$out" in /*) ;; *) out="$PWD/$out" ;; esac
case "$target" in
  darwin-arm64) go_arch=arm64; app_arch=arm64 ;;
  darwin-x64) go_arch=amd64; app_arch=x86_64 ;;
  *) echo "Unsupported LoopForge connector target: $target" >&2; exit 1 ;;
esac

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
app="$stage/LoopForge Connector.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$(dirname "$out")"
cp "$root/desktop/macos/Info.plist" "$app/Contents/Info.plist"
cp "$root/LICENSE" "$root/third_party/go/THIRD_PARTY_NOTICES.txt" "$app/Contents/Resources/"
(
  cd "$root"
  GOOS=darwin GOARCH="$go_arch" CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' \
    -o "$app/Contents/MacOS/agentflow-runner" ./cmd/agentflow-runner
)
xcrun clang -arch "$app_arch" -mmacosx-version-min=12.0 -fobjc-arc -framework Cocoa "$root/desktop/macos/Connector.m" \
  -o "$app/Contents/MacOS/LoopForge Connector"
codesign --force --sign - "$app/Contents/MacOS/agentflow-runner"
codesign --force --sign - "$app"
codesign --verify --strict --deep "$app"
ditto -c -k --sequesterRsrc --keepParent "$app" "$out"
