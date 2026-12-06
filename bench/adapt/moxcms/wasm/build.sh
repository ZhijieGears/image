#!/usr/bin/env bash
# build.sh builds ../moxcms.wasm: moxcms 0.9.2 with src/lib.rs and Cargo.lock, compiled for wasm32-wasip1 by the
# Rust toolchain on PATH (Rust 1.99.1 with the wasm32-wasip1 target, from https://static.rust-lang.org/dist/), crates
# from crates.io as Cargo.lock pins them by checksum. moxcms has SIMD paths for x86 and Arm only; on
# wasm32 its scalar code runs, compiled with simd128 as bench/adapt/libjpegturbo is.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/moxwasm.XXXXXX")"
trap 'rm -rf "$work"' EXIT
cd "$here"
RUSTFLAGS="-C target-feature=+simd128 --remap-path-prefix=$here=/moxwasm --remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=/cargo" CARGO_INCREMENTAL=0 \
	cargo build --release --locked --target wasm32-wasip1 --target-dir "$work/target" >&2
cp "$work/target/wasm32-wasip1/release/moxcms_glue.wasm" "$here/../moxcms.wasm"
