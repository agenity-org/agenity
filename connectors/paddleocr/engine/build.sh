#!/bin/sh
# Builds the engine, and prints where it lies. It comes out the same byte for byte on every machine, and only so does its
# checksum in connectors/paddleocr/files.go say something. Two things would change it: where the sources lie, which goes into the
# messages of a program that breaks off, and the flags, which cargo mixes into the names of everything. So this script
# stands between cargo and the compiler, and tells the compiler alone what those folders are called.
#
#   connectors/paddleocr/engine/build.sh
set -eu
if [ "${ENGINE_SOURCES-}" ]; then
	exec "$@" --remap-path-prefix="$ENGINE_CRATES=crates" --remap-path-prefix="$ENGINE_SOURCES=engine"
fi
cd "$(dirname "$0")"
ENGINE_SOURCES=$(pwd -P) ENGINE_CRATES=$(cd "${CARGO_HOME:-$HOME/.cargo}" && pwd -P)
export ENGINE_SOURCES ENGINE_CRATES
unset CARGO_ENCODED_RUSTFLAGS
RUSTC_WRAPPER=$ENGINE_SOURCES/build.sh RUSTFLAGS='-C target-feature=+simd128' cargo build --quiet --release --locked --target wasm32-unknown-unknown
echo "$ENGINE_SOURCES/target/wasm32-unknown-unknown/release/engine.wasm"
