# Building SoYes for Mac

The native AppKit launcher uses the system WebKit. It starts a bundled Go controller on a temporary loopback address. The launch URL passes through a private pipe. Closing the window closes the controller’s input and shuts down the service. No login item or system daemon is installed.

## Build on macOS

Install Xcode Command Line Tools, Go 1.25.5 or newer, Node 22 or newer with npm, and Python 3.11+. From the repository root run the following.

```sh
npm ci
python3 tools/package.py
tools/verify-mac.sh
```

The Mac build compiles the Objective-C launcher against the native Cocoa and WebKit SDKs for both architectures. It builds the matching Go binaries, creates two universal executables with lipo, signs the helper and bundle ad hoc and packages them with pkgbuild. It writes the ready-to-open bundle to `out/payload/SoYes.app` and the script-free component installer and digest to `downloads`.

The optional verification script expands the package into a temporary directory, checks signatures, both architectures and the controller lifecycle, and checks the launcher against the Apple SDK. It requires a Mac. These local checks cannot substitute for Apple Developer ID signing and notarization, which are outside this preview build.

## Linux cross-build

The cross-build uses the same sources, Go and Node versions plus these command-line tools on PATH.

- LLVM 19 with `clang-19`, `ld64.lld-19` and `llvm-lipo-19`. Set `LLVM_SUFFIX` to change the suffix.
- [apple-codesign 0.29.0](https://github.com/indygreg/apple-platform-rs/releases/tag/apple-codesign%2F0.29.0) for ad-hoc signing with rcodesign.
- [macospkg 0.7.3](https://github.com/deploymenttheory/go-macos-pkg/releases/tag/v0.7.3) for component package creation and payload extraction.

```sh
npm ci
python3 tools/package.py
(cd downloads && sha256sum -c SHA256SUMS)
python3 tests/bundle.py out/unpacked/SoYes.app
```

The Linux build uses the narrow Objective-C declarations in `desktop/cross.h` and the text link interfaces in `tools/llvm.py`. No SDK files or system libraries ship in the installer. The package tool verifies the payload against the bill of materials, then compares every file and executable bit with the staging tree. A separate check walks each Mach-O slice, confirms its CPU, dependencies, SHA-256 code pages, signed plist, nested helper and resource hashes. Ad-hoc signatures contain no certificate chain. The installer itself is unsigned.

## Test the controller and interface

```sh
npm run build
go vet ./...
go test -race ./...
go build -o out/soyes-dev .
python3 tests/lifecycle.py ./out/soyes-dev
python3 -m pip install playwright
python3 -m playwright install chromium
python3 tests/smoke.py ./out/soyes-dev
python3 tests/browser.py
```

Use a Python environment for Playwright. Set `CHROME_BIN` if you have a different Chromium executable. The smoke test creates a disposable music and book collection and plays generated WAV files. The screenshot harness uses hypothetical rooms and media, regenerates the screenshots and exercises grouping, queue and player controls. The Go suite covers mapped shares, mount loss, a large index, simulated Sonos responses, media delivery and feeds.

For development, `out/soyes-dev -serve -data /path/to/test-profile` prints a private loopback URL. Keep it private. Native file panels, Finder sign-in and menu items require the app window. Optional analysis for additional waveform formats uses `SOYES_FFMPEG` set to an absolute path to a trusted local FFmpeg executable.
