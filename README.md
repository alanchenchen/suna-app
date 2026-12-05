<div align="center">

<img src="resources/icon.png" width="112" alt="Suna App icon">

# Suna App

**The desktop client for Suna.**

[![Download](https://img.shields.io/badge/download-latest-7c6bb8?style=for-the-badge)](https://github.com/alanchenchen/suna-app/releases)
[![Website](https://img.shields.io/badge/website-live-7c6bb8?style=for-the-badge)](https://alanchenchen.github.io/suna-app/)
[![CI](https://img.shields.io/github/actions/workflow/status/alanchenchen/suna-app/ci.yml?style=for-the-badge&label=CI)](https://github.com/alanchenchen/suna-app/actions/workflows/ci.yml)

[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Windows-6c6779)](#install)
[![Go](https://img.shields.io/badge/go-1.27.4-00ADD8?logo=go&logoColor=white)](go.mod)
[![Coverage](https://img.shields.io/badge/coverage-81%25-7c6bb8)](docs/development.md#testing)
[![License](https://img.shields.io/badge/license-MIT-6c6779)](LICENSE)
[![Runtime](https://img.shields.io/badge/runtime-required-6c6779)](#suna-app-and-suna-runtime)

**English** · [简体中文](README.zh-CN.md)

</div>

---

Suna is a personal agent that runs on your machine. Suna App is one of the ways to talk to it: a native desktop window instead of a terminal.

## Suna App and Suna Runtime

Suna is two pieces:

- **Suna Runtime** — the daemon that does the work. Agent, tools, memory, MCP, Skills and sessions all live here. It has [its own repository](https://github.com/alanchenchen/suna) and its own releases.
- **Suna App** — a GUI client. It does not contain a Runtime and does not run models.

The App needs a Runtime installed. It connects to the daemon over the public TCP protocol. If the daemon isn't running, the App starts it with `suna serve --json` — that's the same daemon the terminal client uses, not a second one.

Two clients, one Runtime. The App and the TUI read the same `~/.suna`, so a session you started in the terminal shows up in the App, and the other way around.

They version independently. The App has its own tags, the Runtime has its own; whether they work together is decided by the protocol capabilities the Runtime reports at handshake, not by matching version numbers. If there's no Runtime at all, the App can install the paired release into `~/.suna/suna`. A Runtime you installed yourself is never replaced.

```text
┌──────────────┐   ┌──────────────┐
│  Suna App    │   │  TUI (suna)  │
└──────┬───────┘   └──────┬───────┘
       │ public TCP NDJSON │
       └─────────┬─────────┘
        ┌────────▼─────────┐        ┌──────────┐
        │  Suna Runtime    │◄──────►│  ~/.suna │
        │  agent · tools   │        └──────────┘
        └──────────────────┘
```

## Install

Download the build for your platform and architecture from [Releases](https://github.com/alanchenchen/suna-app/releases):

| Platform | Download | How to install |
|---|---|---|
| **macOS** | `suna-<version>-<arch>.dmg` | Open the disk image and drag `Suna.app` into Applications |
| **Windows** | `suna-setup-<version>-<arch>.exe` | Run the installer; it defaults to `%LOCALAPPDATA%\Programs\Suna` and lets you pick another folder |

macOS 13 Ventura or later, and Windows 10 or 11. The App draws with Metal on macOS and Direct3D 11 on Windows, so it needs no extra runtime.

The `.tar.gz` files, update manifests and `.delta` files are for automatic updates, not first-time installation.

**The first launch may be blocked by your OS.** macOS builds are ad-hoc signed without Developer ID or notarization, and Windows builds have no Authenticode signature. Your system may warn about an unidentified developer or ask you to confirm. Automatic updates carry the App's own signature, but that is not the same as OS publisher trust.

## Using it

The window opens on the conversation. The first message creates the session, so you never end up with a list of blank chats. The sidebar appears once you have more than one, and it's how you switch or start another.

- **Chatting** — Enter sends, Shift+Enter adds a line. Paste or drop images to attach them.
- **Tool calls** — one line each, and repeated calls of the same kind stack together. Expand reasoning and subtasks when you want the details.
- **Approvals** — when the agent needs permission or an answer, the card appears in the conversation and waits for you.
- **Long tasks** — switch to another chat and keep going, add a note mid-turn, or stop it. Finished turns show how long they took.
- **Models** — switch with the control left of the input. Providers, models and reasoning live under **Settings → Models**.

**Settings → General** holds the language, the workspace boundary, image attachments and versions. **Settings → Advanced** holds action approvals, memory, Skills and MCP servers. Everyday chats rarely need any of it.

## Data and uninstalling

The App and the terminal Suna share `~/.suna` for sessions, configuration and attachments; the App keeps no second copy. An App-managed Runtime lives there too (`suna`, or `suna.exe` on Windows).

The App's own files live in platform directories:

| | macOS | Windows |
|---|---|---|
| Window state | `~/Library/Application Support/Suna/` | `%APPDATA%\Suna\` |
| Language | `com.alanchenchen.suna` preferences | `%APPDATA%\Suna\` |
| Crash logs | `~/Library/Logs/Suna/` | `%APPDATA%\Suna\logs\` |

To uninstall:

- **macOS** — choose **Uninstall Suna…** from the Suna menu. Dragging the bundle to the Trash removes only the App itself.
- **Windows** — use **Settings → Installed apps**, or run `Uninstall.exe` in the install folder.

Uninstalling removes the App, its known preferences and logs, and a Runtime **only when the App installed it and it isn't in use**. Separately installed or unverified Runtimes are kept.

`~/.suna` stays by default. It's deleted only when you check "also delete shared data" and confirm a second time — that wipes the sessions, configuration, credentials and attachments shared with the terminal client. Silent uninstall on Windows never deletes shared data.

## FAQ

<details>
<summary><b>Do I need to install Suna Runtime separately?</b></summary>

Yes — the App is only a client. There's no Runtime inside the app bundle. If you already use the terminal version, you have one. If not, the App offers to install the paired release when it can't find one.
</details>

<details>
<summary><b>Will an App update touch my Runtime?</b></summary>

Only the relaunch after an App update tries to bring an older App-managed Runtime up to the paired version, and it keeps the old one when it's busy or can't be updated safely. Ordinary launches never check for Runtime updates, and a separately installed Runtime is never touched.
</details>

<details>
<summary><b>Can I use it alongside the terminal client?</b></summary>

Yes. Both talk to the same daemon and read the same `~/.suna`. Closing the App doesn't cancel a task running in the terminal, and the terminal keeps working while the App is open.
</details>

<details>
<summary><b>What's the little robot?</b></summary>

A status indicator. It blinks when idle, narrows its eyes while thinking, breathes while a task runs, and smiles when a turn finishes. With Reduce Motion enabled, or while the window is in the background, it holds still.
</details>

<details>
<summary><b>Why does it say app updates aren't available?</b></summary>

Development builds, unsigned builds and installations in a read-only folder can't update themselves. Use a release build installed somewhere you own.
</details>

## Development

Requires Go 1.27.4+ and an installed Suna Runtime.

```bash
go tool mygo dev      # live reload
go run .              # plain run
go test ./...         # offline tests
go vet ./...
go tool mygo build    # package
```

Architecture, testing conventions, the release process and the website are documented in [`docs/`](docs/).

## Stack

| | |
|---|---|
| **Language & UI** | Go + [MyGo](https://github.com/egoist/mygo) native UI — pure Go, `CGO_ENABLED=0`, GPU drawn |
| **Text** | the system text engine (Core Text / DirectWrite) and system fonts; no bundled fonts |
| **Rich text** | `ui/markdown`, built for streaming LLM replies |
| **Protocol** | JSON-RPC over TCP NDJSON; the first request must be `runtime.hello` |
| **Targets** | macOS 13+ and Windows 10+ |

## Contributing

Issues and pull requests are welcome. Before opening a PR, run the checks in [`docs/development.md`](docs/development.md#commit-checks) and keep the layering rules in [`docs/architecture.md`](docs/architecture.md) intact.

## License

MIT. See [LICENSE](LICENSE).
