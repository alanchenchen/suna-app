# Architecture

Suna App is a standalone desktop client for an installed Suna Runtime. It has its own repository, build and release line, while the Runtime owns all Agent semantics.

## Boundary

```text
┌──────────────────────────────────────────┐
│               Suna App                   │
│                                          │
│  MyGo native UI (Go, GPU)                │
│          │                               │
│  internal/app  ←  orchestration          │
│          │                               │
│  internal/runtime  ← TCP NDJSON client   │
└──────────┼───────────────────────────────┘
           │ public Suna TCP NDJSON protocol
┌──────────▼───────────────────────────────┐
│            Suna Runtime                  │
│  daemon / Agent / Runner / Guard         │
│  tools / memory / MCP / Skills           │
└──────────────────────────────────────────┘
```

The App never imports Runtime private packages, never reads Runtime storage directly, and never starts a second Agent runtime.

## Layers

| Layer | Owns | Must not own |
|---|---|---|
| `internal/protocol` | public wire types, method names | business logic, retries |
| `internal/runtime` | process discovery, launch, TCP framing, install and uninstall | session or agent semantics |
| `internal/session` | session catalog, attach/detach, session methods | timeline rendering |
| `internal/timeline` | delta merge, tool rows, Guard/AskUser, run lifecycle | connection lifecycle |
| `internal/app` | cross-layer orchestration, reconnect, current session, updates | rendering |
| `internal/ui` | MyGo views, theme, motion | business state |

Dependency direction is strictly downward: `ui → app → {session, timeline} → runtime → protocol`. No layer imports a layer above it.

`main.go` only wires: application lifecycle, windows, menus, and the platform uninstall entry points.

## Connection

1. Discover the Runtime: `PATH`, then well-known install locations, then the App-managed `~/.suna/suna`.
2. Run `suna serve --json` and read the authoritative `tcp_endpoint`. Never hardcode a port: the daemon falls back to a random loopback port when the default is taken.
3. Open a TCP connection and send `runtime.hello` as the first request.
4. Validate the capability catalog. `session.list`, `session.attach`, `session.create` and `agent.sendMessage` are required; a missing one means incompatible, not "probably fine".
5. Reject non-loopback endpoints. The transport has no TLS and no authentication, so it is for trusted local processes only.

Optional features are gated on the catalog, never on a version number. A method or notification that is absent is reported as unsupported instead of being attempted.

## Event routing

One connection, one notification callback:

```text
read goroutine
   ├─ has id      → response, matched to the pending request by id
   └─ has method  → notification
                       ├─ timeline: agent.*, session.user_message, session.compact_state
                       ├─ session:  session.updated
                       └─ app:      config.state, memory.state, mcp.updated, skill.*
```

Responses and notifications share a socket but not an order. The client matches responses by `id`, routes notifications by `method`, and never assumes one arrives before the other. Unknown methods are ignored so a newer Runtime does not break an older App.

## State ownership

The Runtime is the only source of truth. On attach, reconnect or session switch the App rebuilds its timeline from the `session.attach` snapshot and keeps no second history.

- Timeline entries are immutable once published; a change produces a new entry version.
- Streaming deltas are merged in the order the Runtime sends them. The App does not add a delay of its own.
- The history projection is cached per timeline revision, so unchanged rows are reused across frames.
- Context compaction changes what the Runtime sends to the model, not the transcript on screen. On `session.compact_state: applied` the App updates the context meter and records the result; it does not reattach or rewrite messages.
- The App does not hold model credentials or execute models.

Appearance is the one exception: the App never reads or writes `config.theme`, which is the TUI's theme name (`~/.suna/themes/*.toml`); writing `light`/`dark` there would overwrite a user's custom theme. It follows the system light/dark setting by default, and the user may override it from Settings with MyGo's `Theme.SetSource`. That override is not persisted: it lasts for the session, so a restart returns to following the system.

## Reconnect

The daemon exits roughly two seconds after the last client leaves. Reconnecting therefore re-runs `suna serve --json` before dialing, rather than retrying the stale endpoint.

The App does not cancel a run on disconnect or exit. The Runtime may cancel a run that is waiting for approval or an answer when the last attached client leaves, as the public detach contract describes. After reconnecting, the App attaches and restores from the authoritative snapshot.

## Updates

Two independent paths:

- **App update** — signed MyGo manifest from GitHub Releases. The App verifies the archive and restarts into the new build.
- **Runtime update** — only after that relaunch, and only for the App-managed binary. The installer verifies the archive checksum, re-checks that the connected process is the one it owns, waits for it to exit, and replaces the file. A busy Runtime, another client, or an unverifiable process leaves the old version in place.

Ordinary launches do not check for Runtime upgrades, and a separately installed Runtime is never replaced.

## Uninstall

Uninstalling is a platform entry point over one shared cleanup path:

- **macOS**: a menu item moves the bundle to the Trash, then cleans known App files.
- **Windows**: the NSIS uninstaller runs `Suna.exe --suna-uninstall=…` before removing the install folder.

Rules:

- Only known App files are removed; user directories are never scanned.
- A managed Runtime is removed only when an installation receipt matches the file identity and contents and no Runtime process is running. Anything unverified is kept.
- `~/.suna` is kept by default. Deleting it requires an explicit opt-in and a second confirmation, because it is shared with the terminal client.
- Silent Windows uninstall never deletes shared data.

## Packaging

App and Runtime are released independently. The App ships alone and manages a Runtime install only when none is found.

Release artifacts per target: macOS `.app` + `.dmg`, Windows `.exe` + NSIS installer, plus update archives and manifests. The installer does not bundle the Runtime.

Minimum systems are macOS 13 Ventura and Windows 10, declared by `macos.minimumSystemVersion` in `mygo.json` and by the Go toolchain for Windows. Both are the floor the toolchain supports, not a guess: a lower macOS value would only change the bundle's `LSMinimumSystemVersion` while the binary still asks for 13, which is how a macOS 12 user ends up with an app that will not open.
