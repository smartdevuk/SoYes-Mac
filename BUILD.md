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

The optional verification script expands the package into a temporary directory, checks signatures, both architectures and the controller lifecycle, and checks the launcher against the Apple SDK. It requires a Mac. These local checks cannot substitute for Apple Developer ID signing and notarization, which are outside this build.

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

## Rooms, sharing and video checks

Build the UI and `out/soyes-dev` first. The guest tests open an isolated loopback listener and use simulated playback. They exercise two separate links, voting, transport, the volume ceiling, disconnection and layouts from phone to tablet. Point `SOYES_BROWSER_TEST` at a Python executable with Playwright installed. Install Chromium or set `CHROME_BIN`. For WebKit, install the Playwright WebKit browser and set `SOYES_WEBKIT=1`.

```sh
node --test tests/*.mjs
SOYES_BROWSER_TEST="$(command -v python3)" go test -count=1 -v ./internal/party
ffmpeg -v error -f lavfi -i testsrc2=size=480x270:rate=25 -f lavfi -i sine=frequency=480:sample_rate=48000 -t 12 -c:v libx264 -preset ultrafast -pix_fmt yuv420p -g 25 -c:a aac -ac 2 out/sample.mp4
SOYES_VIDEO="$PWD/out/sample.mp4" python3 tests/browser.py film.py
```

The video test uses generated sound and a simulated receiver. It checks the encoded notes, silence and soundtrack, calibration, pause, seek and cleanup. FFmpeg is used in this test, and the application uses its own [replaceable encoder](third_party/README.md). Physical speaker latency depends on the household.


### Video player regression checks

Run `tests/browser.py player.py` with the same Python environment as `film.py` for the built-in clip, single seek on release, room volume, subtitles, fullscreen frame checks and the tab-player controls. The source and speaker endpoints are simulated.

For a real encoder and decoder test, set `SOYES_WATCH_BROWSER` to the path to Python with Playwright, set `CHROME_BIN` to Chrome and make FFmpeg available. Run `go test -run TestWatch -v -count=1 .` in the repository root. Add `SOYES_TEST_CHROME_TAB=1` to share a generated clock and tone between two isolated headless Chrome tabs. This test measures picture delay, decodes the MP3 and verifies shutdown.

### Integrated YouTube player

Run `python tests/browser.py online_browser.py` to check search, retry, room confirmation, both media clocks, seeking, Measure and a timestamped link with simulated speakers. Set `SOYES_PLAYER_SHOTS` to an empty directory for screenshots. The fixture uses the bundled MP4. `go test ./internal/youtube` checks input parsing, format selection, track bounds and expired or closed session keys.

Set `SOYES_LIVE_VIDEO=1` only for an optional network check. This sends a query for the public Blender Foundation test film to YouTube, then loads and seeks the recording signed out. An unavailable video or connection can fail this check. The continuous integration tests use a local recording.

Set `SOYES_WEBKIT=1` in a macOS environment with Playwright WebKit for the Web Audio and MP4 check.
