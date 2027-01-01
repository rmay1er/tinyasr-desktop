<div align="center">

<img src="../icon.png" width="128" alt="Иконка TinyASR Desktop">

# TinyASR Desktop

**Офлайн-диктовка для macOS и Linux. Зажал клавишу, сказал, отпустил — текст напечатан.**

[![Релиз](https://img.shields.io/github/v/release/rmay1er/tinyasr-desktop?color=0A84FF&label=релиз)](https://github.com/rmay1er/tinyasr-desktop/releases/latest)
![macOS 13+](https://img.shields.io/badge/macOS-13%2B-000000?logo=apple)
![Apple Silicon](https://img.shields.io/badge/Apple%20Silicon-only-555555)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
[![Лицензия: GPL v3](https://img.shields.io/badge/License-GPLv3-blue)](../LICENSE)

[English](../README.md) · **Русский** · [Українська](README.uk.md)

<img src="hero.jpg" width="100%" alt="TinyASR Desktop на MacBook">

</div>

Неофициальное десктопное приложение для [TinyASR](https://github.com/dkaraush/tinyasr).
Речь распознаётся на твоём Mac: аудио никуда не отправляется, аккаунт не нужен.

<p align="center"><img src="demo.gif" width="736" alt="Диктовка в TextEdit через TinyASR Desktop"></p>

## Возможности

- **Диктовка по клавише** в любом приложении. По умолчанию правый ⌘, можно назначить сочетание модификаторов.
- **Три режима:** вставка после отпускания · черновик во время речи · печать по словам.
- **Языки.** Русский, английский и украинский доступны сразу. Нажми на выбранный язык в панели: там можно скачать другие языки, выбрать один из установленных или удалить ненужный пакет. Каждая загрузка проверяется: повреждённый или подменённый файл не установится.
- **CLI** для расшифровки аудиофайлов, удобно для AI-агентов.
- **Тихие обновления** из релизов GitHub. Хочешь решать сам? Нажми на значок правой кнопкой: там их можно выключить или проверить новую версию вручную.

Язык интерфейса — как в системе: русский или английский.

## Быстрая установка

macOS 13 или новее на Apple Silicon. Одна команда в Терминале:

```bash
curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh | sh
```

Потом разреши **Микрофон** и **Универсальный доступ**, когда приложение попросит.

## Установка вручную

Приложение не нотаризовано Apple, поэтому macOS блокирует файлы, скачанные браузером
(«Apple could not verify…»). Перед открытием сними метку карантина.

1. Скачай `.dmg` из [релизов](https://github.com/rmay1er/tinyasr-desktop/releases/latest) и выполни:

   ```bash
   xattr -d com.apple.quarantine ~/Downloads/tinyasr-desktop-*.dmg
   ```

2. Открой `.dmg` и перетащи приложение в **Программы**.
3. Если macOS всё равно блокирует приложение, выполни:

   ```bash
   xattr -dr com.apple.quarantine "/Applications/TinyASR Desktop.app"
   ```

4. Запусти и разреши **Микрофон** и **Универсальный доступ** (чтобы следить за клавишей и вставлять текст).

Приложение живёт в строке меню. Режим, язык и клавиши — по клику на значок. По правому клику можно включить или выключить автообновление, проверить новую версию и выйти.

<sub>Удаление (настройки остаются): <code>curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh &#124; sh -s -- --uninstall</code></sub>

## CLI

При запуске приложение создаёт команду `tinyasr`:

```bash
tinyasr transcribe voice.m4a
tinyasr transcribe interview.mp3 --lang en --json
cat note.wav | tinyasr transcribe -
```

Ей не нужны запущенное приложение и сеть, поэтому её могут вызывать агенты
(Claude Code, Codex и другие). Форматы и коды выхода — в `tinyasr transcribe --help`.

Ссылка кладётся в первую папку, куда можно писать без пароля: `/opt/homebrew/bin`,
`/usr/local/bin`, иначе `~/.local/bin` (при необходимости добавь её в `PATH`).
Чужой `tinyasr` не перезаписывается.

## Приватность

Распознавание полностью локальное. При установке языка приложение скачивает пакет с Hugging Face и проверяет его SHA-256. Обновления проверяются на GitHub при запуске и раз в 6 часов. Новая версия заработает со следующего запуска. Чтобы приложение само не обращалось к GitHub, нажми на значок правой кнопкой и выключи **Автообновление**.

Настройки лежат в `~/Library/Application Support/tinyasr-desktop/`.

## Ограничения

- После вставки в буфере обмена восстанавливается только текст.
- Сочетание для записи составляется только из ⌘ ⇧ ⌥ ⌃ fn и F1–F20.
- CLI читает файл в память целиком: очень длинным записям нужно много памяти.

## Linux

В GNOME для буфера обмена ничего устанавливать не нужно. В других средах на Wayland, например в KDE Plasma, установи пакет `wl-clipboard`: без него приложение не сможет вставить текст и напишет об этом в панели.

Для GNOME 48+ на Wayland. В KDE Plasma 6 есть те же системные интерфейсы, но там приложение ещё не проверено.
Одна команда ставит последний релиз, root не нужен:

```bash
curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh | sh
```

Или скачай `.deb` или `.rpm` из [Releases](https://github.com/rmay1er/tinyasr-desktop/releases/latest). Как собрать самому: [Сборка из исходников](#сборка-из-исходников).

<sub>Удалить (настройки останутся): <code>curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh &#124; sh -s -- --uninstall</code></sub>

При первом запуске система задаст два вопроса:

1. **Удалённый рабочий стол:** включи разрешение на удалённое управление и подтверди. Так приложение нажимает клавиши вставки.
2. **Комбинации клавиш:** подтверди или сначала выбери другие. По умолчанию Super+Alt+Space.

Открывать панель одним щелчком по верхней строке и размывать фон под окном GNOME разрешает только
расширениям. Чтобы было так, выполни команду, затем выйди из сеанса и войди снова:

```bash
tinyasr gnome-extension install
```

Отличия от macOS:

- Держи клавиши, пока говоришь, или нажми их один раз, чтобы начать, и ещё раз, чтобы закончить.
- В режиме «По словам» сочетание из нескольких клавиш можно только нажимать: с зажатыми клавишами Wayland смешал бы их с текстом.
  Одну клавишу без модификаторов, например F9, можно держать, как на macOS. Пока текст появляется, не двигай курсор.
- Волна показывается внизу экрана: где текстовый курсор, приложения не знают.
- В терминалы текст вставляется через Ctrl+Shift+V, в остальные приложения через Ctrl+V. Если терминал не распознан, выбери клавиши в панели, в строке «Вставка».
- Для CLI нужен `ffmpeg`. Настройки лежат в `~/.config/tinyasr-desktop/`.

## Планы

- [ ] CLI для Windows
- [ ] Приложение для Windows
- [ ] Linux: KDE Plasma, X11, ARM64

## Сборка из исходников

Нужны Go 1.27+, Rust (`cargo`), `git` и Xcode Command Line Tools.

```bash
go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.18
./engine/build.sh   # собирает движок и скачивает модели
mygo build          # build/darwin-arm64/TinyASR Desktop.app
```

В Linux нужны Go, Rust, `git` и компилятор C; результат лежит в `build/linux-amd64/`.
Тесты: `go test ./...`, а `./linux/e2e/run.sh` проверяет приложение целиком в отдельном невидимом сеансе GNOME.

Без `-sign` подпись ad hoc, и macOS спрашивает разрешения заново после каждой сборки.
Если публикуешь форк, замени `updates` в `mygo.json` на свой репозиторий и ключ.

## Лицензия

[GPL-3.0](../LICENSE) © 2026 Ruslan

<sub>Сделано на <a href="https://github.com/egoist/mygo">MyGo</a> ·
распознавание — <a href="https://github.com/dkaraush/tinyasr">TinyASR</a> ·
определение речи — <a href="https://github.com/snakers4/silero-vad">Silero VAD</a> ·
<a href="../THIRD_PARTY_LICENSES">сторонние лицензии</a></sub>
