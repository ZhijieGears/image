#!/usr/bin/env bash
# build.sh builds ../little_exif.wasm: little_exif 0.6.23 with src/lib.rs and Cargo.lock, compiled for wasm32-wasip1 by
# the Rust toolchain on PATH (Rust 1.99.1 with the wasm32-wasip1 target, from https://static.rust-lang.org/dist/),
# crates from crates.io as Cargo.lock pins them by checksum.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/lxwasm.XXXXXX")"
trap 'rm -rf "$work"' EXIT
cd "$here"
RUSTFLAGS="--remap-path-prefix=$here=/lxwasm --remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=/cargo" CARGO_INCREMENTAL=0 \
	cargo build --release --locked --target wasm32-wasip1 --target-dir "$work/target" >&2
cp "$work/target/wasm32-wasip1/release/little_exif_glue.wasm" "$here/../little_exif.wasm"
