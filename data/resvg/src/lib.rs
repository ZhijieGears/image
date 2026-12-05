// The C ABI resvg.wasm exports to ops/svg.go (wasm32-wasip1 reactor, resvg 0.50.0):
// rs_alloc and rs_free manage buffers in linear memory, rs_font loads the only fonts text may use, rs_size
// parses a document and gives its size in CSS pixels, rs_render draws it into a premultiplied RGBA buffer.
use std::cell::RefCell;
use std::sync::Arc;

use resvg::tiny_skia;
use resvg::usvg;

thread_local! {
    static FONTS: RefCell<Arc<usvg::fontdb::Database>> = RefCell::new(Arc::new(usvg::fontdb::Database::new()));
}

#[unsafe(no_mangle)]
pub extern "C" fn rs_alloc(len: u32) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len as usize);
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

#[unsafe(no_mangle)]
pub extern "C" fn rs_free(p: *mut u8, len: u32) {
    drop(unsafe { Vec::from_raw_parts(p, 0, len as usize) });
}

#[unsafe(no_mangle)]
pub extern "C" fn rs_font(p: *const u8, len: u32) -> u32 {
    let data = unsafe { std::slice::from_raw_parts(p, len as usize) }.to_vec();
    let mut db = usvg::fontdb::Database::new();
    db.load_font_data(data);
    let n = db.len() as u32;
    let first = db.faces().next().and_then(|f| f.families.first().map(|(n, _)| n.clone()));
    if let Some(family) = first {
        db.set_serif_family(family.clone());
        db.set_sans_serif_family(family.clone());
        db.set_monospace_family(family.clone());
        db.set_cursive_family(family.clone());
        db.set_fantasy_family(family);
    }
    FONTS.with(|f| *f.borrow_mut() = Arc::new(db));
    n
}

fn options() -> usvg::Options<'static> {
    let fontdb = FONTS.with(|f| f.borrow().clone());
    let family = fontdb
        .faces()
        .next()
        .and_then(|f| f.families.first().map(|(n, _)| n.clone()))
        .unwrap_or_default();
    let data = usvg::ImageHrefResolver::default_data_resolver();
    usvg::Options {
        font_family: family,
        fontdb,
        image_href_resolver: usvg::ImageHrefResolver {
            resolve_data: Box::new(move |mime, bytes, opts| match mime {
                "image/svg+xml" => None,
                _ => data(mime, bytes, opts),
            }),
            resolve_string: Box::new(|_, _| None),
        },
        ..usvg::Options::default()
    }
}

fn parse(p: *const u8, len: u32) -> Option<usvg::Tree> {
    let doc = unsafe { std::slice::from_raw_parts(p, len as usize) };
    usvg::Tree::from_data(doc, &options()).ok()
}

#[unsafe(no_mangle)]
pub extern "C" fn rs_size(p: *const u8, len: u32, size: *mut f32) -> i32 {
    match parse(p, len) {
        Some(t) => {
            unsafe {
                *size = t.size().width();
                *size.add(1) = t.size().height();
            }
            0
        }
        None => 1,
    }
}

#[unsafe(no_mangle)]
pub extern "C" fn rs_render(p: *const u8, len: u32, w: u32, h: u32, out: *mut u8) -> i32 {
    let Some(t) = parse(p, len) else { return 1 };
    let buf = unsafe { std::slice::from_raw_parts_mut(out, (w as usize) * (h as usize) * 4) };
    buf.fill(0);
    let Some(mut pm) = tiny_skia::PixmapMut::from_bytes(buf, w, h) else { return 2 };
    let sx = w as f32 / t.size().width();
    let sy = h as f32 / t.size().height();
    resvg::render(&t, tiny_skia::Transform::from_scale(sx, sy), &mut pm);
    0
}
