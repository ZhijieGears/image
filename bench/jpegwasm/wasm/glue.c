// glue.c: the encoder bench/jpegwasm calls in jpeg.wasm, over libjpeg-turbo 3.2.1 (jpeglib.h).
#include <stdio.h>
#include <stdlib.h>
#include "jpeglib.h"

__attribute__((export_name("lj_alloc"))) void *lj_alloc(size_t n) { return malloc(n); }
__attribute__((export_name("lj_free"))) void lj_free(void *p) { free(p); }

// wasm32-wasip1 has no setjmp without the exception-handling proposal (wasi-sdk 34, include/wasm32-wasip1/setjmp.h),
// which wazero v1.12.0 does not implement (https://wazero.io/specs/): a fatal error traps, the call fails and wasmpool
// drops the instance.
static void bail(j_common_ptr c) {
	(void)c;
	__builtin_trap();
}
static void quiet(j_common_ptr c, int level) { (void)c; (void)level; }

// out[0] receives the address of the JPEG stream (free it with lj_free) and out[1] its length.
__attribute__((export_name("lj_encode"))) void lj_encode(const unsigned char *rgba, int width, int height, int quality,
	unsigned long *out) {
	struct jpeg_compress_struct c;
	struct jpeg_error_mgr err;
	unsigned char *buf = NULL;
	unsigned long len = 0;
	c.err = jpeg_std_error(&err);
	err.error_exit = bail;
	err.emit_message = quiet;
	jpeg_create_compress(&c);
	jpeg_mem_dest(&c, &buf, &len);
	c.image_width = (JDIMENSION)width;
	c.image_height = (JDIMENSION)height;
	c.input_components = 4;
	c.in_color_space = JCS_EXT_RGBA;
	jpeg_set_defaults(&c);
	jpeg_set_quality(&c, quality, TRUE);
	jpeg_start_compress(&c, TRUE);
	while (c.next_scanline < c.image_height) {
		JSAMPROW row = (JSAMPROW)(rgba + (size_t)c.next_scanline * (size_t)width * 4);
		jpeg_write_scanlines(&c, &row, 1);
	}
	jpeg_finish_compress(&c);
	jpeg_destroy_compress(&c);
	out[0] = (unsigned long)buf;
	out[1] = len;
}
