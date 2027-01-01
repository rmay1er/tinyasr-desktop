<div align="center">

<img src="icon.png" width="128" alt="TinyASR Desktop icon">

# TinyASR Desktop

**Offline push-to-talk dictation for macOS and Linux. Hold a key, speak, release — the text is typed for you.**

[![Release](https://img.shields.io/github/v/release/rmay1er/tinyasr-desktop?color=0A84FF)](https://github.com/rmay1er/tinyasr-desktop/releases/latest)
[![Linux GNOME Wayland](https://img.shields.io/badge/Linux-GNOME%20Wayland-3584E4)](#linux)
![macOS 13+](https://img.shields.io/badge/macOS-13%2B-000000?logo=apple)
![Apple Silicon](https://img.shields.io/badge/Apple%20Silicon-only-555555)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue)](LICENSE)

**English** · [Русский](docs/README.ru.md) · [Українська](docs/README.uk.md)

<img src="docs/hero.jpg" width="100%" alt="TinyASR Desktop on a MacBook">

</div>

An unofficial desktop app for [TinyASR](https://github.com/dkaraush/tinyasr).
Speech recognition runs on your computer. Audio stays local and no account is needed.

**[Linux setup](#linux)** · **[macOS setup](#macos-quick-install)** · **[Speech languages](#speech-languages)**

<p align="center"><img src="docs/demo.gif" width="736" alt="Dictating into TextEdit with TinyASR Desktop"></p>

## Features

- **Push-to-talk** from any app. Use Super+Alt+Space on Linux or right ⌘ on macOS by default.
- **Three modes:** insert after release · live preview while you speak · type word by word.
- **Speech languages** include English, Russian and Ukrainian out of the box. Install additional languages and regional variants on demand. Every download is checked, so a damaged or altered file is never installed.
- **CLI** to transcribe audio files, handy for AI agents.
- **Silent updates** from GitHub releases. Prefer to decide yourself? Right-click the app icon to turn them off or check for a new version.

The interface follows the system language: Russian or English.

## Speech languages

Click the current language in the tray panel on Linux or the menu bar panel on macOS.

1. Search by name or code, such as `Arabic`, `ar-EG` or `de`. Installed languages appear first.
2. Choose **Install** to download a pack. The panel shows the download size and progress. You can cancel, or choose **Retry** after a failure. Retries start over.
3. Click an installed language to use it. The selection applies to the next recording and becomes the CLI default.
4. To free space, switch to a different pack and choose **Remove**. Check the list of affected codes before confirming. For example, French and German share one download. The active pack and the built-in English, Russian and Ukrainian pack cannot be removed.

The app verifies each downloaded archive against a pinned SHA-256 digest before unpacking it. Installed packs work offline and live in the `models/` folder inside the [settings directory](#privacy). If a selected pack goes missing, the app falls back to English on startup. An explicit CLI language request never downloads a pack automatically.

## macOS quick install

macOS 13 or later on Apple Silicon. One command in Terminal:

```bash
curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh | sh
```

Then allow **Microphone** and **Accessibility** when the app asks.

## macOS manual install

The app is not notarized by Apple, so macOS blocks files downloaded with a browser
("Apple could not verify…"). Remove the quarantine flag before opening them.

1. Download the `.dmg` from [Releases](https://github.com/rmay1er/tinyasr-desktop/releases/latest), then run:

   ```bash
   xattr -d com.apple.quarantine ~/Downloads/tinyasr-desktop-*.dmg
   ```

2. Open the `.dmg` and drag the app into **Applications**.
3. If macOS still blocks the app, run:

   ```bash
   xattr -dr com.apple.quarantine "/Applications/TinyASR Desktop.app"
   ```

4. Open the app and allow **Microphone** and **Accessibility** (used to watch the record key and to paste).

The app lives in the menu bar. Click its icon to choose the mode, language and keys. Right-click it to turn automatic updates on or off, check for a new version or quit.

<sub>Uninstall (settings are kept): <code>curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh &#124; sh -s -- --uninstall</code></sub>

## CLI

The Linux installer provides the `tinyasr` command. On macOS the app creates it at launch.

```bash
tinyasr transcribe voice.m4a
tinyasr transcribe interview.mp3 --lang en --json
tinyasr transcribe speech.wav --lang ar-EG  # after installing Arabic
cat note.wav | tinyasr transcribe -
```

It works without the app running and without a network, so agents such as
Claude Code or Codex can call it. See `tinyasr transcribe --help` for formats and exit codes.

On macOS the link goes to the first directory writable without a password: `/opt/homebrew/bin`,
`/usr/local/bin`, otherwise `~/.local/bin` (add it to `PATH` if needed).
An existing `tinyasr` of another program is never overwritten.

## Privacy

Recognition is fully local. Installing a language downloads a model from [Telegram’s TinyASR repository on Hugging Face](https://huggingface.co/TelegramMessenger/TinyASR/tree/main/models). Builds with automatic updates enabled contact GitHub at launch and every 6 hours. A new version applies on the next launch. To stop these checks, right-click the app icon and turn **Automatic updates** off.

Settings and downloaded packs are stored under `$XDG_CONFIG_HOME/tinyasr-desktop/` (usually `~/.config/tinyasr-desktop/`) on Linux and `~/Library/Application Support/tinyasr-desktop/` on macOS.

## Limitations

- Only text is restored to the clipboard after pasting.
- On macOS a record shortcut can use ⌘ ⇧ ⌥ ⌃ fn and F1–F20 only.
- The CLI reads the whole file into memory, so very long recordings need a lot of it.

## Linux

The tested target is **GNOME 48+ on Wayland, x86-64**. KDE Plasma and Linux ARM64 are untested. Install GTK 4.14 or later. The transcription CLI also needs `ffmpeg`.

**Clipboard support** is built in. On GNOME, no extra clipboard tools are needed. On other Wayland desktops that restrict background clipboard access, installing `wl-clipboard` can help. TinyASR uses the optional helpers only when both `wl-copy` and `wl-paste` are available, and falls back to the built-in clipboard if a helper fails.

One command installs the latest release, no root needed:

```bash
curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh | sh
```

Or take the `.deb` or `.rpm` from [Releases](https://github.com/rmay1er/tinyasr-desktop/releases/latest). To build it yourself, see [Build from source](#build-from-source).

<sub>Uninstall (settings are kept): <code>curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh &#124; sh -s -- --uninstall</code></sub>

Launch **TinyASR Desktop** from the applications menu after installation. GNOME uses the installed desktop entry to associate permissions and shortcuts with the app.

On the first run the system asks two questions:

1. **Remote Desktop:** turn on "Allow Remote Interaction" and press **Share**. This lets the app press the paste keys.
2. **Keyboard shortcuts:** press **Add**, or choose other keys first. The default is Super+Alt+Space.

GNOME lets only extensions react to one click in the top bar and blur what is behind a window.
To open the panel that way, run this, then log out and back in:

```bash
tinyasr gnome-extension install
```

What differs from macOS:

- Hold the keys while you speak, or tap them once to start and once more to stop.
- In "By word" mode, a shortcut with several keys can only be tapped: Wayland would mix the text with keys you hold.
  A single key without modifiers, such as F9, can be held as on macOS. Do not move the cursor while the text appears.
- The wave shows at the bottom of the screen, as apps cannot see where the text cursor is.
- Terminals get Ctrl+Shift+V, other apps Ctrl+V. If your terminal is not recognized, set **Paste with** in the panel.
- The CLI needs `ffmpeg`. Settings are stored in `~/.config/tinyasr-desktop/`.

## Roadmap

- [ ] Detect the spoken language automatically among installed languages, with manual selection available.
- [ ] Decode WAV files in the app so Linux users only need `ffmpeg` for other formats.
- [ ] Import language packs manually on offline computers
- [ ] CLI for Windows
- [ ] Desktop app for Windows
- [ ] Linux: KDE Plasma, X11, ARM64

## Build from source

Both platforms need Go 1.27.4+, Rust (`cargo`), `git`, `curl`, `gunzip` and a C compiler. On macOS install the Xcode Command Line Tools.

```bash
go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.18
./engine/build.sh   # builds the engine and downloads the models
mygo build          # builds for the current platform
```

On x86-64 Linux, find the installer, DEB, RPM and archive in `build/linux-amd64/`. On Apple Silicon, the app is in `build/darwin-arm64/`.
Tests: `go test ./...`, and `./linux/e2e/run.sh` for the whole app in a separate headless GNOME session.

To test an actual Arabic pack download and recognition engine startup in a temporary directory, run `TINYASR_TEST_DOWNLOAD=1 go test -run TestOfficialPack ./internal/desktop` after building the engine.

On macOS, without `-sign` the app is signed ad hoc, and macOS asks for permissions again after each rebuild.
If you publish a fork, change `updates` in `mygo.json` to your own repository and key.

## License

[GPL-3.0](LICENSE) © 2026 Ruslan

<sub>Built with <a href="https://github.com/egoist/mygo">MyGo</a> ·
speech recognition by <a href="https://github.com/dkaraush/tinyasr">TinyASR</a> ·
voice detection by <a href="https://github.com/snakers4/silero-vad">Silero VAD</a> ·
<a href="THIRD_PARTY_LICENSES">third-party licenses</a></sub>
