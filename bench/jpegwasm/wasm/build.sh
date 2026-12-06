#!/usr/bin/env bash
# build.sh LIBJPEG_TURBO_TARBALL WASI_SDK_TARBALL builds ../jpeg.wasm: the libjpeg-turbo 3.2.1 sources
# (https://github.com/libjpeg-turbo/libjpeg-turbo/releases/download/3.2.1/libjpeg-turbo-3.2.1.tar.gz, sha256
# c27ad72a68da151177929aa969ae773a2da5ac2af9ce946079314fdac8cece7f) with glue.c, compiled by wasi-sdk 34
# (wasi-sdk-34.0-x86_64-linux.tar.gz, sha256 b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4).
set -euo pipefail
[[ $# -eq 2 ]] || { echo "usage: build.sh LIBJPEG_TURBO_TARBALL WASI_SDK_TARBALL" >&2; exit 2; }
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d "${TMPDIR:-/tmp}/jpegwasm.XXXXXX")"
trap 'rm -rf "$work"' EXIT

mkdir "$work/sdk" "$work/obj" "$work/gen"
tar -xzf "$2" -C "$work/sdk" --strip-components=1
sdk="$work/sdk"
tar -xzf "$1" -C "$work"
src="$work/libjpeg-turbo-3.2.1"

# The headers CMakeLists.txt would configure, with its defaults (WITH_ARITH_ENC, WITH_ARITH_DEC, no WITH_JPEG8) and
# no SIMD: wasm32 has 4-byte size_t and unsigned long.
sed -e 's/@JPEG_LIB_VERSION@/62/' -e 's/@VERSION@/3.2.1/' -e 's/@LIBJPEG_TURBO_VERSION_NUMBER@/3002001/' \
	-e 's/#cmakedefine C_ARITH_CODING_SUPPORTED 1/#define C_ARITH_CODING_SUPPORTED 1/' \
	-e 's/#cmakedefine D_ARITH_CODING_SUPPORTED 1/#define D_ARITH_CODING_SUPPORTED 1/' \
	-e 's/#cmakedefine WITH_SIMD 1//' -e 's/#cmakedefine RIGHT_SHIFT_IS_UNSIGNED 1//' \
	"$src/src/jconfig.h.in" >"$work/gen/jconfig.h"
sed -e 's/@BUILD@/wasi-sdk-34/' -e 's/@HIDDEN@/__attribute__((visibility("hidden")))/' \
	-e 's/@INLINE@/__inline__ __attribute__((always_inline))/' -e 's/@THREAD_LOCAL@//' \
	-e 's/@CMAKE_PROJECT_NAME@/libjpeg-turbo/' -e 's/@VERSION@/3.2.1/' -e 's/@SIZE_T@/4/' \
	-e 's/#cmakedefine HAVE_BUILTIN_CTZL/#define HAVE_BUILTIN_CTZL/' -e 's/#cmakedefine HAVE_INTRIN_H//' \
	-e 's/#cmakedefine C_ARITH_CODING_SUPPORTED 1/#define C_ARITH_CODING_SUPPORTED 1/' \
	-e 's/#cmakedefine D_ARITH_CODING_SUPPORTED 1/#define D_ARITH_CODING_SUPPORTED 1/' \
	-e 's/#cmakedefine WITH_SIMD 1//' -e 's/@SIMD_ARCHITECTURE@/NONE/' -e 's/#cmakedefine WITH_SIMDE 0//' \
	-e 's/#cmakedefine WITH_PROFILE//' \
	"$src/src/jconfigint.h.in" >"$work/gen/jconfigint.h"
sed -e 's/@COPYRIGHT_YEAR@/1991-2026/' "$src/src/jversion.h.in" >"$work/gen/jversion.h"

# The JPEG_SOURCES of CMakeLists.txt with the arithmetic coder.
sources=$(sed -n '/^set(JPEG_SOURCES src\/jcapimin.c/,/)$/p' "$src/CMakeLists.txt" | tr -d '()' | tr ' ' '\n' | grep '\.c$')
flags=(--target=wasm32-wasip1 --sysroot="$sdk/share/wasi-sysroot" -O2 -msimd128 -I"$work/gen" -I"$src/src" -w
	-ffile-prefix-map="$work"=jpegwasm -ffile-prefix-map="$here"=jpegwasm)
n=0
for f in $sources src/jaricom.c src/jcarith.c src/jdarith.c; do
	n=$((n + 1))
	echo "$sdk/bin/clang ${flags[*]} -c $src/$f -o $work/obj/$(printf %04d $n).o"
done >"$work/commands"
echo "$sdk/bin/clang ${flags[*]} -c $here/glue.c -o $work/obj/glue.o" >>"$work/commands"
xargs -P "${JOBS:-$(nproc)}" -I{} sh -c '{}' <"$work/commands"
"$sdk/bin/clang" "${flags[@]}" -mexec-model=reactor -Wl,--strip-all "$work"/obj/*.o -o "$here/../jpeg.wasm"
