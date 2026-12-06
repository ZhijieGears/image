// The C ABI moxcms.wasm exports to bench/adapt/moxcms (wasm32-wasip1 reactor, moxcms 0.9.2): mx_alloc and mx_free
// manage buffers in linear memory, mx_transform converts 8-bit RGBA from one ICC profile to another.
use moxcms::{ColorProfile, Layout, RenderingIntent, TransformOptions};

#[unsafe(no_mangle)]
pub extern "C" fn mx_alloc(len: u32) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len as usize);
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

#[unsafe(no_mangle)]
pub extern "C" fn mx_free(p: *mut u8, len: u32) {
    drop(unsafe { Vec::from_raw_parts(p, 0, len as usize) });
}

#[unsafe(no_mangle)]
pub extern "C" fn mx_transform(src: *const u8, src_len: u32, dst: *const u8, dst_len: u32, px: *const u8, n: u32, gray: u32, out: *mut u8) -> u32 {
    let src = unsafe { std::slice::from_raw_parts(src, src_len as usize) };
    let dst = unsafe { std::slice::from_raw_parts(dst, dst_len as usize) };
    let (Ok(src), Ok(dst)) = (ColorProfile::new_from_slice(src), ColorProfile::new_from_slice(dst)) else { return 1 };
    let channels = if gray == 1 { 2 } else { 4 };
    let layout = if gray == 1 { Layout::GrayAlpha } else { Layout::Rgba };
    let opts = TransformOptions { rendering_intent: RenderingIntent::RelativeColorimetric, ..Default::default() };
    let Ok(t) = src.create_transform_8bit(Layout::Rgba, &dst, layout, opts) else { return 1 };
    let input = unsafe { std::slice::from_raw_parts(px, 4 * n as usize) };
    let output = unsafe { std::slice::from_raw_parts_mut(out, channels * n as usize) };
    if t.transform(input, output).is_err() {
        return 1;
    }
    0
}
