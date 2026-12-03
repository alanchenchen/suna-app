# Development

## Requirements

- Go 1.27.4 or newer.
- An installed Suna Runtime for running the App. Tests do not need one.
- `makensis` for Windows installers when building on macOS (CI installs it with Homebrew).

## Commands

```bash
go tool mygo dev      # live reload: rebuild and restart on Go changes
go run .              # plain run
go test ./...         # offline tests
go test -race ./...   # concurrency, protocol client, cancellation
go vet ./...
gofmt -l .
go build ./...
go tool mygo build    # package
```

`go tool mygo` runs the CLI version pinned by the `tool` line in `go.mod`, so every checkout builds with the same toolchain.

## Layout

```text
main.go              lifecycle, windows, menus, platform uninstall entry
uninstall*.go        shared cleanup plus per-platform entry points
packaging/           NSIS include used by the Windows installer
internal/protocol/   public wire types and method names
internal/runtime/    discovery, launch, TCP client, install, uninstall
internal/session/    session catalog and session methods
internal/timeline/   timeline state machine
internal/app/        orchestration, reconnect, updates
internal/ui/         MyGo views
internal/version/    build version
locales/             en and zh-Hans catalogs
tools/               icon generator, release metadata and staging
docs/                this directory
```

## Testing

Tests are offline, fast and deterministic:

- `internal/runtime` uses a fake Runtime: a real TCP listener speaking the public protocol. No real daemon, network or credentials.
- `internal/timeline` and `internal/session` test pure state logic with protocol fixtures.
- `internal/ui` uses `ui.Tester` to render views without a window and assert on semantic text, not pixels.
- Uninstall tests build fixtures in `t.TempDir()` and assert that unrelated files, linked targets and files changed after planning survive.

Tests that need a real Runtime are marked `integration` and stay out of the default run.

Coverage is measured across packages, so code exercised by another package's tests counts:

```bash
go test -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
```

The README badge is a static number, not a live service; update it when the figure moves meaningfully. CI prints the current total on macOS.

## Adding a protocol method

1. Add the wire types to `internal/protocol/payload.go`, following the [Runtime's public TCP client contract](https://github.com/alanchenchen/suna/blob/main/docs/tcp-client.md) for the version being validated. Do not invent fields.
2. Add the method or notification name to `internal/protocol/methods.go`.
3. Gate the call on the capability catalog from `runtime.hello`; never branch on a version number.
4. Put the call in the owning layer: `session` for session methods, `timeline` for agent methods, `app` for cross-layer flows.
5. Cover the state transition with a test, including the unsupported case.

## UI conventions

- Views are pure functions of state; every frame rebuilds from `app.App`. There is no hidden global store.
- Streaming deltas are merged in order in `internal/timeline`. Publish received text immediately; reuse the history projection when it has not changed.
- Long lists use `ui.List`, which builds only visible rows.
- Use the semantic colors from `internal/ui/theme.go`; reserve emphasis for interactive controls, status and the pet. The App follows the system light/dark setting only: `config.theme` belongs to the TUI and must not be read or written here.
- Keep motion restrained and respect Reduce Motion. Inactive or hidden windows do not schedule animation frames.
- Every state needs text plus icon or color, keyboard reachability and an accessible label.

## Releases

Push an annotated `vMAJOR.MINOR.PATCH` tag (optionally with a prerelease suffix); its annotation becomes the GitHub release notes, excluding the final `Runtime-Version: vX.Y.Z` trailer. The release workflow requires the `UPDATER_PRIVATE_KEY` GitHub Actions secret to contain the MyGo base64 Ed25519 private key matching `updates.publicKey`. It builds both macOS architectures and both Windows installers, verifies every update archive and delta signature, stages the manifests and installers, and uploads them to a draft before publishing. An existing release is never overwritten; inspect and remove a failed draft before retrying. Prereleases are marked as such and do not become GitHub's latest stable update feed.

Choose the official stable Runtime release used for development and validation (`suna version`), or validate a newer stable release. Put its tag in the App tag's final `Runtime-Version: vX.Y.Z` paragraph. CI checks the official archive, architecture and public TCP handshake on each native target and stamps the same version into the binary and update manifests. The manifest field is a preview only; the verified new App uses its own stamped version when updating a managed Runtime after relaunch. Ordinary launches do not attempt an upgrade. Compatibility still depends on the capability catalog.

Development builds normally reuse an installed Runtime. To test first install with a locally packaged build, stamp the tested tag explicitly:

```bash
MYGO_LDFLAGS='-X github.com/alanchenchen/suna-app/internal/runtime.pairedReleaseTag=vX.Y.Z' go tool mygo build
```

An unstamped build never guesses a version or downloads `latest`.

Update signing is separate from operating-system code signing: the current configuration does not provide Apple Developer ID/notarization or Windows Authenticode credentials. A successful workflow therefore does not establish OS publisher trust or guarantee a warning-free install.

## Website

`website/` is a static page published by GitHub Pages with GitHub Actions as the source (`.github/workflows/pages.yml`), not from a branch folder. It has no build step: plain HTML, CSS and JavaScript. Keep it dependency-free, and keep the download links pointing at GitHub Releases. `node website/check.mjs website` verifies that both locales define every key the page uses; the workflow runs it before publishing.

The screenshots in `website/assets/` are rendered by the App itself, not drawn by hand. After changing copy or visuals, regenerate them with:

```bash
MYGO_LOCALE=en      SNAPSHOT=1 go test -run TestWebsiteAssets ./internal/ui
MYGO_LOCALE=zh-Hans SNAPSHOT=1 go test -run TestWebsiteAssets ./internal/ui
```

The hero demo is hand-written DOM in `website/` rather than screenshots: it can type, stream and reveal a card, which a still image cannot.

## Commit checks

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./...
git diff --check
git status --short
```
