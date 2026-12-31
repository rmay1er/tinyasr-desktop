#!/bin/sh
# Builds tasr-bin and puts it with the models into the app resources.
# Run before mygo build.
set -e
HERE=$(cd "$(dirname "$0")" && pwd)
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64)
    TARGET=darwin-arm64 LIBS=
    # The same minimum macOS as the app, otherwise the engine targets the current one.
    export MACOSX_DEPLOYMENT_TARGET=13.0 ;;
  Linux-x86_64) TARGET=linux-amd64 LIBS="-lpthread -lm -ldl" ;;
  Linux-aarch64) TARGET=linux-arm64 LIBS="-lpthread -lm -ldl" ;;
  *) echo "unsupported system: $(uname -sm)" >&2; exit 1 ;;
esac
DEST="$HERE/../resources/$TARGET"
SRC="$HERE/.build/tinyasr"
REV=c2e03f26442ab2e4b9e14c3919a85eede2f86d84
HF=https://huggingface.co/TelegramMessenger/TinyASR/resolve/0b8ad96c026b90e3d47e20fa2b3d7b0c87a68239/models

if [ ! -d "$SRC" ]; then
  git clone -q --filter=blob:none --sparse --no-checkout https://github.com/dkaraush/tinyasr.git "$SRC"
  git -C "$SRC" sparse-checkout set src include
  git -C "$SRC" checkout -q "$REV"
fi
cargo build --release --features c-api --manifest-path "$SRC/Cargo.toml"

# Some systems have only sha256sum, others only shasum.
sha256() {
  if command -v sha256sum >/dev/null; then sha256sum; else shasum -a 256; fi < "$1" | cut -d' ' -f1
}

# model NAME SUM: the sum of the unpacked file. Files already downloaded are checked too.
model() {
  file="$DEST/models/$1"
  [ -f "$file" ] && [ "$(sha256 "$file")" = "$2" ] && return
  curl -sSfL "$HF/$1.gz" | gunzip > "$file.part"
  if [ "$(sha256 "$file.part")" != "$2" ]; then
    rm -f "$file.part"
    echo "SHA-256 mismatch: $1" >&2
    exit 1
  fi
  mv "$file.part" "$file"
}

mkdir -p "$DEST/models"
model en-ru-uk.tzf 78ab8bfdf294829dcc804ec9403283bb9ce4e69483ea59812c49ea5934b7ee69
model silero_vad.onnx f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31

cc -O2 -I"$SRC/include" "$HERE/tasr.c" "$SRC/target/release/libtinyasr.a" $LIBS -o "$DEST/tasr-bin"
echo "OK: $DEST"
