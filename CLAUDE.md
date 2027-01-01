# TinyASR Desktop

Offline push-to-talk dictation for macOS (Apple Silicon) and Linux (GNOME on Wayland, x86-64).
Go with [MyGo](https://github.com/egoist/mygo) for the native UI. Speech is recognized by a child
process, `tasr-bin`, built from [TinyASR](https://github.com/dkaraush/tinyasr).

## Commands

```bash
./engine/build.sh                  # engine and models into resources/, needed before tests and builds
go vet ./... && go test -race ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go vet ./...   # checks the Linux code from macOS
mygo build                         # app for the current platform, in build/
mygo build -platform linux/amd64   # needs resources/linux-amd64 with a Linux engine
./linux/e2e/run.sh                 # whole app in a hidden GNOME session, Linux only
```

`go test` does not cover the recording itself, key handling or pasting on macOS: try those by hand.
On Linux `linux/e2e/gnome.py` covers them, with `--words`, `--hold` and `--extension`.

## Layout

`main.go` only chooses between the `tinyasr` command and the app.

| Path | What it does |
|---|---|
| `internal/desktop` | tray icon and menu, panel, languages, wave, sounds, updates |
| `internal/dictation` | one recording from the key press to the inserted text, in all three modes |
| `internal/cli` | the `tinyasr` command |
| `internal/asr` | runs `tasr-bin`: audio in, drafts and final text out |
| `internal/hotkey` | record keys: event tap on macOS, GlobalShortcuts portal on Linux |
| `internal/paste` | inserts text: ⌘V or typing on macOS, RemoteDesktop portal on Linux |
| `internal/portal` | XDG Desktop Portal calls; `portaltest` is a fake portal for tests |
| `internal/recorder`, `caret`, `models`, `config`, `i18n` | microphone, text cursor, language packs, settings, interface language |
| `engine/` | `tasr.c`, the wrapper around TinyASR, and its build script |
| `linux/` | GNOME Shell extension and the end-to-end test |

`internal/dictation` knows nothing about the interface: it talks to it through the `View` interface.
Platform code lives in `*_darwin.go` and `*_linux.go` files with the same functions.

## Rules

- Comments, logs, test messages and commits are in English. Cyrillic stays only in the Russian interface,
  language names, translated READMEs and tests that need it.
- Every interface string goes through `i18n.T(russian, english)`.
- One topic per branch and pull request, squash merge, [Conventional Commits](https://www.conventionalcommits.org).
- Raise `version` in `mygo.json` when the app itself changes, once per release. Not for docs, CI or refactoring.
- `README.md` is the main one. Keep `docs/README.ru.md` and `docs/README.uk.md` in step with it.
- Keep dependencies and abstractions few.

## Things that are easy to break

- **UI thread.** `dictation.View` methods are called from other goroutines. Change signals and windows only
  inside `mygo.RunOnMain`.
- **Recording state** and settings belong to the single goroutine in `dictation.Service.Run`. Change settings with
  `Service.Change`.
- **A lost key release leaves the microphone on.** Never drop `Up` or `Cancel` events. The macOS event tap callback
  must not block, so `hasRoom` keeps space for them.
- **macOS, By word mode** types while the record key is held: typed events carry no modifiers, and nothing is erased
  once `Listener.Inputs` shows that the user typed or clicked.
- **Wayland** mixes typed text with held modifiers, so on Linux typing waits for the release of the keys.
- **Clipboard on Wayland.** Outside GNOME only the focused window gets it, and the built-in clipboard reports success
  without writing. `wl-clipboard` is required there. In GNOME do not use `wl-copy`: it takes the focus.
- **Keyboard layouts** without Latin letters have no V, see `internal/paste/layout_linux.go`.
- **GNOME extension** uses Shell internals. Check it on each new GNOME version and add that to `metadata.json`.
- **Signing on macOS.** Microphone and Accessibility permissions are tied to the signature. An unsigned (ad hoc)
  rebuild makes macOS ask again.
- **Engine revision and models** are pinned in `engine/build.sh`, models by SHA-256. After changing `REV`, delete
  `engine/.build` and rebuild the engine for every platform.

## CI

A pull request runs the Linux job. Add the `macos` label to run macOS too. A push to `main` runs both.
