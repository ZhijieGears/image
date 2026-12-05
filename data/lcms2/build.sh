#!/usr/bin/env bash
# build.sh LCMS2_TARBALL WASI_SDK_TARBALL OUT builds lcms2.wasm, the colour engine of convertColor, to OUT: the Little
# CMS 2.20 sources in src/ with glue.c, compiled by wasi-sdk 34. data/build runs it with the archives its recipe pins
# by sha256 and checks the result.
set -euo pipefail
[[ $# -eq 3 ]] || { echo "usage: build.sh LCMS2_TARBALL WASI_SDK_TARBALL OUT" >&2; exit 2; }
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/lcms2wasm.XXXXXX")"
trap 'rm -rf "$work"' EXIT

mkdir "$work/sdk" "$work/obj"
tar -xzf "$2" -C "$work/sdk" --strip-components=1
sdk="$work/sdk"
tar -xzf "$1" -C "$work" lcms2-2.20/src lcms2-2.20/include
src="$work/lcms2-2.20"

# CMS_NO_PTHREADS: a wasm32-wasip1 module has no threads; lcms2.h then uses no mutexes.
flags=(--target=wasm32-wasip1 --sysroot="$sdk/share/wasi-sysroot" -O2 -msimd128 -DCMS_NO_PTHREADS=1
	-DCMS_NO_REGISTER_KEYWORD=1 -I"$src/include" -I"$src/src" -w
	-ffile-prefix-map="$work"=lcms2 -ffile-prefix-map="$here"=lcms2)
n=0
for f in "$src"/src/*.c "$here/glue.c"; do
	n=$((n + 1))
	echo "$sdk/bin/clang ${flags[*]} -c $f -o $work/obj/$(printf %04d $n).o"
done >"$work/commands"
xargs -P "${JOBS:-$(nproc)}" -I{} sh -c '{}' <"$work/commands"
"$sdk/bin/clang" "${flags[@]}" -mexec-model=reactor -Wl,--strip-all "$work"/obj/*.o -o "$3"
