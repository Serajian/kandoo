#!/bin/sh
# Puts the files that turn speech into text in a folder: the engine and the model
# of tinyasr. They are large, so git holds only where they are and what they must
# be. A file that is there already is not fetched again.
# Usage: packaging/speech.sh build/speech
set -eu
dir=${1:?usage: packaging/speech.sh FOLDER}
code=https://raw.githubusercontent.com/dkaraush/tinyasr/39021c5372df3d311c9968583c60331e03ab097b
models=https://huggingface.co/TelegramMessenger/TinyASR/resolve/7a22af6ecb5b28aab96afb92be6b528b079a4d7d/models
mkdir -p "$dir"

get() { # name, address, sha256
	file=$dir/$1
	echo "$3  $file" | shasum -a 256 -c --status 2>/dev/null && return
	curl -fsSL --retry 3 -o "$file.part" "$2"
	echo "$3  $file.part" | shasum -a 256 -c --status || { echo "$1 is not the file it should be" >&2; rm "$file.part"; exit 1; }
	mv "$file.part" "$file"
}
get tinyasr.wasm "$code/web/tinyasr.wasm" feaf674f85b66ff80243397f3c10f103d5eef92ffae277490601ea45af2eb0e7
get en-fa.tzf.gz "$models/en-fa.tzf.gz" 026ec5da9f9eede7619f2c18e1fe2766a389dd6368f998572d2edc7cb9e36411
get silero_vad.onnx.gz "$models/silero_vad.onnx.gz" 4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13
