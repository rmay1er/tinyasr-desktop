<div align="center">

<img src="../icon.png" width="128" alt="Іконка TinyASR Desktop">

# TinyASR Desktop

**Офлайн-диктування для macOS та Linux. Затиснув клавішу, сказав, відпустив, і текст надруковано.**

[![Реліз](https://img.shields.io/github/v/release/rmay1er/tinyasr-desktop?color=0A84FF&label=реліз)](https://github.com/rmay1er/tinyasr-desktop/releases/latest)
![macOS 13+](https://img.shields.io/badge/macOS-13%2B-000000?logo=apple)
![Apple Silicon](https://img.shields.io/badge/Apple%20Silicon-only-555555)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
[![Ліцензія: GPL v3](https://img.shields.io/badge/License-GPLv3-blue)](../LICENSE)

[English](../README.md) · [Русский](README.ru.md) · **Українська**

<img src="hero.jpg" width="100%" alt="TinyASR Desktop на MacBook">

</div>

Неофіційний десктопний застосунок для [TinyASR](https://github.com/dkaraush/tinyasr).
Мовлення розпізнається на твоєму Mac: аудіо нікуди не надсилається, обліковий запис не потрібен.

<p align="center"><img src="demo.gif" width="736" alt="Диктування в TextEdit через TinyASR Desktop"></p>

## Можливості

- **Диктування за клавішею** в будь-якому застосунку. За замовчуванням правий ⌘, можна призначити поєднання модифікаторів.
- **Три режими:** вставка після відпускання · чернетка під час мовлення · друк по словах.
- **Мови.** Українська, англійська й російська доступні одразу. Натисни на вибрану мову в панелі: там можна завантажити інші мови, вибрати одну зі встановлених або видалити непотрібний пакет. Кожне завантаження перевіряється: пошкоджений або підмінений файл не встановиться.
- **CLI** для розшифрування аудіофайлів, зручно для AI-агентів.
- **Тихі оновлення** з релізів GitHub. Хочеш вирішувати сам? Натисни на значок правою кнопкою: там їх можна вимкнути або перевірити нову версію вручну.

Інтерфейс залежить від мови системи: російський або англійський.

## Швидке встановлення

macOS 13 або новіша на Apple Silicon. Одна команда в Терміналі:

```bash
curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh | sh
```

Потім дозволь доступ до **мікрофона** та **універсального доступу**, коли застосунок попросить.

## Встановлення вручну

Застосунок не нотаризований Apple, тому macOS блокує файли, завантажені браузером
("Apple could not verify…"). Зніми карантинну позначку перед відкриттям.

1. Завантаж `.dmg` з [Releases](https://github.com/rmay1er/tinyasr-desktop/releases/latest) і виконай:

   ```bash
   xattr -d com.apple.quarantine ~/Downloads/tinyasr-desktop-*.dmg
   ```

2. Відкрий `.dmg` і перетягни застосунок у **Applications**.
3. Якщо macOS все одно блокує застосунок, виконай:

   ```bash
   xattr -dr com.apple.quarantine "/Applications/TinyASR Desktop.app"
   ```

4. Відкрий застосунок і дозволь **мікрофон** та **універсальний доступ** (потрібен, щоб стежити за клавішею запису та вставляти текст).

Застосунок живе в рядку меню. Натисни на його значок, щоб вибрати режим, мову та клавіші. Правою кнопкою можна ввімкнути або вимкнути автооновлення, перевірити нову версію та вийти.

<sub>Видалення (налаштування залишаються): <code>curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh &#124; sh -s -- --uninstall</code></sub>

## CLI

Під час запуску застосунок створює команду `tinyasr`:

```bash
tinyasr transcribe voice.m4a
tinyasr transcribe interview.mp3 --lang uk --json
cat note.wav | tinyasr transcribe -
```

Вона працює без запущеного застосунку та без мережі, тож її можуть викликати агенти
на кшталт Claude Code чи Codex. Формати та коди виходу: `tinyasr transcribe --help`.

Посилання створюється в першій теці, доступній для запису без пароля: `/opt/homebrew/bin`,
`/usr/local/bin`, інакше `~/.local/bin` (за потреби додай її в `PATH`).
Чужий наявний `tinyasr` ніколи не перезаписується.

## Приватність

Розпізнавання повністю локальне. Під час встановлення мови застосунок завантажує пакет із Hugging Face і перевіряє його SHA-256. Оновлення перевіряються на GitHub під час запуску та кожні 6 годин. Нова версія застосовується з наступного запуску. Щоб застосунок сам не звертався до GitHub, натисни на значок правою кнопкою і вимкни **Automatic updates**.

Налаштування зберігаються в `~/Library/Application Support/tinyasr-desktop/`.

## Обмеження

- Після вставки в буфер обміну повертається лише текст.
- У поєднанні для запису можна використовувати тільки ⌘ ⇧ ⌥ ⌃ fn та F1–F20.
- CLI читає файл у пам'ять повністю, тому дуже довгі записи потребують багато пам'яті.

## Linux

У GNOME для буфера обміну не потрібно нічого встановлювати. В інших середовищах на Wayland, наприклад у KDE Plasma, встанови пакет `wl-clipboard`: без нього застосунок не зможе вставити текст і напише про це в панелі.

Для GNOME 48+ на Wayland. KDE Plasma 6 має ті самі системні інтерфейси, але там застосунок ще не перевірено.
Одна команда встановлює останній реліз, root не потрібен:

```bash
curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh | sh
```

Або завантаж `.deb` чи `.rpm` з [Releases](https://github.com/rmay1er/tinyasr-desktop/releases/latest). Як зібрати самому: [Збірка з вихідного коду](#збірка-з-вихідного-коду).

<sub>Видалити (налаштування залишаться): <code>curl -fsSL https://github.com/rmay1er/tinyasr-desktop/releases/latest/download/install.sh &#124; sh -s -- --uninstall</code></sub>

Під час першого запуску система поставить два запитання:

1. **Віддалений робочий стіл:** увімкни дозвіл на віддалене керування та підтвердь. Так застосунок натискає клавіші вставки.
2. **Комбінації клавіш:** підтвердь або спершу вибери інші. Типово це Super+Alt+Space.

Відкривати панель одним клацанням на верхній панелі та розмивати тло під вікном GNOME дозволяє лише
розширенням. Щоб було так, виконай команду, потім вийди із сеансу та увійди знову:

```bash
tinyasr gnome-extension install
```

Відмінності від macOS:

- Тримай клавіші, поки говориш, або натисни їх один раз, щоб почати, і ще раз, щоб закінчити.
- У режимі «По словах» комбінацію з кількох клавіш можна лише натискати: затиснуті клавіші Wayland змішав би з текстом.
  Одну клавішу без модифікаторів, наприклад F9, можна тримати, як на macOS. Поки текст з'являється, не рухай курсор.
- Хвиля показується внизу екрана: застосунки не знають, де текстовий курсор.
- У термінали текст вставляється через Ctrl+Shift+V, в інші застосунки через Ctrl+V. Якщо термінал не розпізнано, вибери клавіші в панелі, у рядку «Paste with».
- Для CLI потрібен `ffmpeg`. Налаштування зберігаються в `~/.config/tinyasr-desktop/`.

## Плани

- [ ] CLI для Windows
- [ ] Десктопний застосунок для Windows
- [ ] Linux: KDE Plasma, X11, ARM64

## Збірка з вихідного коду

Потрібні Go 1.27+, Rust (`cargo`), `git` та Xcode Command Line Tools.

```bash
go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.18
./engine/build.sh   # збирає рушій і завантажує моделі
mygo build          # build/darwin-arm64/TinyASR Desktop.app
```

У Linux потрібні Go, Rust, `git` та компілятор C; результат лежить у `build/linux-amd64/`.
Тести: `go test ./...`, а `./linux/e2e/run.sh` перевіряє весь застосунок в окремому невидимому сеансі GNOME.

Без `-sign` застосунок підписується ad hoc, і macOS після кожної перезбірки знову просить дозволи.
Якщо публікуєш форк, заміни `updates` у `mygo.json` на свій репозиторій і ключ.

## Ліцензія

[GPL-3.0](../LICENSE) © 2026 Ruslan

<sub>Створено на <a href="https://github.com/egoist/mygo">MyGo</a> ·
розпізнавання мовлення: <a href="https://github.com/dkaraush/tinyasr">TinyASR</a> ·
визначення голосу: <a href="https://github.com/snakers4/silero-vad">Silero VAD</a> ·
<a href="../THIRD_PARTY_LICENSES">ліцензії сторонніх бібліотек</a></sub>
