#!/bin/sh
# Optional release check on a Mac. This extracts and verifies the installer
# without installing it, granting privacy permissions or contacting speakers.
set -eu
cd "$(dirname "$0")/.."
test "$(uname -s)" = Darwin || { echo "Run this check on a Mac." >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd downloads && shasum -a 256 -c SHA256SUMS)
version=$(node -p "require('./package.json').version")
pkgutil --expand-full "downloads/SoYes-$version-mac-universal.pkg" "$tmp/pkg"
app="$tmp/pkg/Payload/SoYes.app"
plutil -lint "$app/Contents/Info.plist"
codesign --verify --strict --deep --verbose=2 "$app"
for name in SoYes soyes-core; do
    lipo "$app/Contents/MacOS/$name" -verify_arch x86_64 arm64
done
python3 tests/bundle.py "$app"
python3 tests/lifecycle.py "$app/Contents/MacOS/soyes-core"
# Keep SDK type validation independent of the cross-build declarations.
xcrun clang -fobjc-arc -fblocks -Wall -fsyntax-only -mmacosx-version-min=13.0 desktop/main.m
