#!/bin/sh
# Puts the engine that turns speech into text, tinyasr, in a folder. git holds
# only where it is and what it must be. The languages are not part of the app:
# core/speech fetches those the user asks for.
# Usage: packaging/speech.sh build/speech
set -eu
dir=${1:?usage: packaging/speech.sh FOLDER}
from=https://raw.githubusercontent.com/dkaraush/tinyasr/39021c5372df3d311c9968583c60331e03ab097b/web/tinyasr.wasm
file=$dir/tinyasr.wasm

right() { echo "feaf674f85b66ff80243397f3c10f103d5eef92ffae277490601ea45af2eb0e7  $1" | shasum -a 256 -c --status 2>/dev/null; }
right "$file" && exit
mkdir -p "$dir"
curl -fsSL --retry 3 -o "$file.part" "$from"
right "$file.part" || { echo "tinyasr.wasm is not the file it should be" >&2; rm "$file.part"; exit 1; }
mv "$file.part" "$file"
