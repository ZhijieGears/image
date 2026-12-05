// Native benchmark of Rust candidates for devkit v0.12.2 gearbench, driven by native/image_parts.py:
// image-parts CANDIDATE DIR runs DIR/<n>.case (key=value parameters) on DIR/<n>.in, writes DIR/<n>.out once,
// then prints "value <ns> <cpu-ns> <B>" per sample and "mem <bytes>" when GEARBENCH_MEM=1. A decoded image is
// written as RAW0, width and height (u32 little endian), channels (u8) and the pixels.
use std::alloc::{GlobalAlloc, Layout, System};
use std::collections::HashMap;
use std::io::Cursor;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::Instant;

struct Counting;

static ALLOCATED: AtomicUsize = AtomicUsize::new(0);
static LIVE: AtomicUsize = AtomicUsize::new(0);

unsafe impl GlobalAlloc for Counting {
    unsafe fn alloc(&self, l: Layout) -> *mut u8 {
        ALLOCATED.fetch_add(l.size(), Ordering::Relaxed);
        LIVE.fetch_add(l.size(), Ordering::Relaxed);
        unsafe { System.alloc(l) }
    }
    unsafe fn dealloc(&self, p: *mut u8, l: Layout) {
        LIVE.fetch_sub(l.size(), Ordering::Relaxed);
        unsafe { System.dealloc(p, l) }
    }
    unsafe fn realloc(&self, p: *mut u8, l: Layout, n: usize) -> *mut u8 {
        ALLOCATED.fetch_add(n, Ordering::Relaxed);
        LIVE.fetch_add(n, Ordering::Relaxed);
        LIVE.fetch_sub(l.size(), Ordering::Relaxed);
        unsafe { System.realloc(p, l, n) }
    }
}

#[global_allocator]
static A: Counting = Counting;

struct Case {
    p: HashMap<String, String>,
    input: Vec<u8>,
}

impl Case {
    fn get(&self, k: &str) -> u32 {
        self.p.get(k).and_then(|v| v.parse().ok()).unwrap_or(0)
    }
    fn s(&self, k: &str) -> &str {
        self.p.get(k).map(String::as_str).unwrap_or("")
    }
}

fn raw(w: u32, h: u32, ch: u8, pix: Vec<u8>) -> Vec<u8> {
    let mut out = b"RAW0".to_vec();
    out.extend(w.to_le_bytes());
    out.extend(h.to_le_bytes());
    out.push(ch);
    out.extend(pix);
    out
}

fn cpu_ns() -> u128 {
    let mut ts = libc_timespec { tv_sec: 0, tv_nsec: 0 };
    unsafe { clock_gettime(CLOCK_PROCESS_CPUTIME_ID, &mut ts) };
    ts.tv_sec as u128 * 1_000_000_000 + ts.tv_nsec as u128
}

const CLOCK_PROCESS_CPUTIME_ID: i32 = 2;

#[repr(C)]
struct libc_timespec {
    tv_sec: i64,
    tv_nsec: i64,
}

unsafe extern "C" {
    fn clock_gettime(clk: i32, ts: *mut libc_timespec) -> i32;
}

// Exif tags as the Gear's ExifTag lists them: "ifd tag type value" lines, the value in its notation (bytes in hex,
// numbers in decimal, rationals as n/d, several values joined by spaces), the IFD pointers left out.
fn type_name(t: u16) -> &'static str {
    ["", "byte", "ascii", "short", "long", "rational", "sbyte", "undefined", "sshort", "slong", "srational", "float", "double"].get(t as usize).copied().unwrap_or("")
}

fn exif_value(t: u16, b: &[u8], le: bool) -> String {
    let u16_ = |v: &[u8]| if le { u16::from_le_bytes([v[0], v[1]]) } else { u16::from_be_bytes([v[0], v[1]]) };
    let u32_ = |v: &[u8]| if le { u32::from_le_bytes([v[0], v[1], v[2], v[3]]) } else { u32::from_be_bytes([v[0], v[1], v[2], v[3]]) };
    match t {
        2 => String::from_utf8_lossy(b.split(|&c| c == 0).next().unwrap_or(&[])).into_owned(),
        1 | 6 | 7 => b.iter().map(|v| format!("{v:02x}")).collect(),
        3 => b.chunks_exact(2).map(|v| u16_(v).to_string()).collect::<Vec<_>>().join(" "),
        8 => b.chunks_exact(2).map(|v| (u16_(v) as i16).to_string()).collect::<Vec<_>>().join(" "),
        4 => b.chunks_exact(4).map(|v| u32_(v).to_string()).collect::<Vec<_>>().join(" "),
        9 => b.chunks_exact(4).map(|v| (u32_(v) as i32).to_string()).collect::<Vec<_>>().join(" "),
        5 => b.chunks_exact(8).map(|v| format!("{}/{}", u32_(v), u32_(&v[4..]))).collect::<Vec<_>>().join(" "),
        10 => b.chunks_exact(8).map(|v| format!("{}/{}", u32_(v) as i32, u32_(&v[4..]) as i32)).collect::<Vec<_>>().join(" "),
        11 => b.chunks_exact(4).map(|v| f32::from_bits(u32_(v)).to_string()).collect::<Vec<_>>().join(" "),
        12 => b.chunks_exact(8).map(|v| f64::from_bits((u32_(if le { &v[4..] } else { v }) as u64) << 32 | u32_(if le { v } else { &v[4..] }) as u64).to_string()).collect::<Vec<_>>().join(" "),
        _ => String::new(),
    }
}

fn pointer(ifd: &str, tag: u16) -> bool {
    matches!((ifd, tag), ("ifd0", 0x8769) | ("ifd0", 0x8825) | ("exif", 0xa005) | ("ifd1", 0x8769) | ("ifd1", 0x8825))
}

fn exif_lines(tags: impl Iterator<Item = (String, u16, u16, String)>) -> Vec<u8> {
    let mut lines: Vec<String> = tags.filter(|(ifd, tag, t, _)| !pointer(ifd, *tag) && !type_name(*t).is_empty()).map(|(ifd, tag, t, v)| format!("{ifd}\t{tag}\t{}\t{v}", type_name(t))).collect();
    lines.sort();
    lines.join("\n").into_bytes()
}

fn little_exif_type(fmt: &str) -> little_exif::filetype::FileExtension {
    use little_exif::filetype::FileExtension;
    match fmt {
        "png" => FileExtension::PNG { as_zTXt_chunk: false },
        "webp" => FileExtension::WEBP,
        "heic" => FileExtension::HEIF,
        _ => FileExtension::JPEG,
    }
}

thread_local! {
    static MARKS: std::cell::RefCell<HashMap<String, image::RgbaImage>> = std::cell::RefCell::new(HashMap::new());
    static FONTS: std::cell::RefCell<HashMap<String, std::rc::Rc<ab_glyph::FontVec>>> = std::cell::RefCell::new(HashMap::new());
}

fn go_round(v: f64) -> i64 {
    (v + 0.5).floor() as i64
}

// The Gear's placement (ops.ApplyWatermark): the stamp's top-left corners.
fn mark_places(c: &Case, bw: i64, bh: i64, sw: i64, sh: i64) -> Vec<(i64, i64)> {
    let f = |k: &str, d: f64| c.p.get(k).and_then(|v| v.parse().ok()).unwrap_or(d);
    let margin = go_round(f("margin", 0.02) * bw as f64);
    let pos = c.p.get("position").map(String::as_str).unwrap_or("bottom-right");
    if pos == "tile" {
        let sp = f("spacing", 1.0);
        let (sx, sy) = (go_round(sw as f64 * (1.0 + sp)).max(1), go_round(sh as f64 * (1.0 + sp)).max(1));
        let mut out = Vec::new();
        let mut y = margin;
        while y < bh {
            let mut x = margin;
            while x < bw {
                out.push((x, y));
                x += sx;
            }
            y += sy;
        }
        return out;
    }
    let (mut x, mut y) = ((bw - sw).div_euclid(2), (bh - sh).div_euclid(2));
    if matches!(pos, "left" | "top-left" | "bottom-left") {
        x = margin;
    }
    if matches!(pos, "right" | "top-right" | "bottom-right") {
        x = bw - sw - margin;
    }
    if matches!(pos, "top" | "top-left" | "top-right") {
        y = margin;
    }
    if matches!(pos, "bottom" | "bottom-left" | "bottom-right") {
        y = bh - sh - margin;
    }
    vec![(x, y)]
}

fn hex_rgb(s: &str) -> [u8; 3] {
    let s = s.trim_start_matches('#');
    let v = |i: usize| u8::from_str_radix(s.get(i..i + 2).unwrap_or("ff"), 16).unwrap_or(255);
    [v(0), v(2), v(4)]
}

fn imageproc_watermark(c: &Case, w: u32, h: u32) -> Option<Vec<u8>> {
    use ab_glyph::{Font, ScaleFont};
    use image::{GrayImage, Luma, Rgba, RgbaImage};
    let mut base = RgbaImage::from_raw(w, h, c.input.clone())?;
    let f = |k: &str, d: f64| c.p.get(k).and_then(|v| v.parse().ok()).unwrap_or(d);
    let width = f("size", 0.25) * w as f64;
    let mut stamp = if let Some(path) = c.p.get("mark") {
        let m = MARKS.with(|m| m.borrow_mut().entry(path.clone()).or_insert_with(|| image::open(path).unwrap().to_rgba8()).clone());
        let (mw, mh) = (go_round(width).max(1) as u32, go_round(width * m.height() as f64 / m.width() as f64).max(1) as u32);
        image::imageops::resize(&m, mw, mh, image::imageops::FilterType::Lanczos3)
    } else {
        let ttf = c.s("ttf").to_string();
        let font = FONTS.with(|m| m.borrow_mut().entry(ttf.clone()).or_insert_with(|| std::rc::Rc::new(ab_glyph::FontVec::try_from_vec(std::fs::read(&ttf).unwrap()).unwrap())).clone());
        let text = c.s("content").replace("%20", " ");
        let adv = |scale: f32| {
            let sf = font.as_scaled(scale);
            text.chars().map(|ch| sf.h_advance(font.glyph_id(ch))).sum::<f32>()
        };
        let scale = 100.0 * width as f32 / adv(100.0);
        let sf = font.as_scaled(scale);
        let outline = !c.s("outline").is_empty();
        let pad = if outline { go_round(scale as f64 / 20.0).max(1) as u32 } else { 0 };
        let (tw, th) = ((width.ceil() as u32) + 2 * pad, (sf.ascent() - sf.descent()).ceil() as u32 + 2 * pad);
        let mut mask = GrayImage::new(tw, th);
        imageproc::drawing::draw_text_mut(&mut mask, Luma([255]), pad as i32, pad as i32, scale, &*font, &text);
        let color = hex_rgb(if c.s("color").is_empty() { "#ffffff" } else { c.s("color") });
        let mut st = RgbaImage::new(tw, th);
        if outline {
            let edge = imageproc::morphology::dilate(&mask, imageproc::distance_transform::Norm::LInf, pad.min(255) as u8);
            let oc = hex_rgb(c.s("outline"));
            for (x, y, p) in edge.enumerate_pixels() {
                st.put_pixel(x, y, Rgba([oc[0], oc[1], oc[2], p[0]]));
            }
        }
        for (x, y, p) in mask.enumerate_pixels() {
            image::Pixel::blend(st.get_pixel_mut(x, y), &Rgba([color[0], color[1], color[2], p[0]]));
        }
        st
    };
    let angle = f("angle", 0.0);
    if angle != 0.0 {
        stamp = imageproc::geometric_transformations::rotate_about_center_no_crop(&stamp, -(angle as f32).to_radians(), imageproc::geometric_transformations::Interpolation::Bilinear, imageproc::geometric_transformations::Border::Constant(Rgba([0, 0, 0, 0])));
    }
    let op = f("opacity", 0.5);
    for p in stamp.pixels_mut() {
        p[3] = go_round(p[3] as f64 * op) as u8;
    }
    for (x, y) in mark_places(c, w as i64, h as i64, stamp.width() as i64, stamp.height() as i64) {
        image::imageops::overlay(&mut base, &stamp, x, y);
    }
    Some(base.into_raw())
}

fn run(cand: &str, c: &Case, font: &Option<std::sync::Arc<resvg::usvg::fontdb::Database>>) -> Option<Vec<u8>> {
    let (w, h, ch) = (c.get("w"), c.get("h"), c.get("ch"));
    match (cand, c.s("op")) {
        ("zune-jpeg", "decode") => {
            let opts = zune_core::options::DecoderOptions::default().jpeg_set_out_colorspace(zune_core::colorspace::ColorSpace::RGBA);
            let mut d = zune_jpeg::JpegDecoder::new_with_options(zune_core::bytestream::ZCursor::new(&c.input), opts);
            let pix = d.decode().ok()?;
            let (dw, dh) = d.dimensions()?;
            Some(raw(dw as u32, dh as u32, 4, pix))
        }
        ("zune-png", "decode") => {
            let opts = zune_core::options::DecoderOptions::default().png_set_strip_to_8bit(true).png_set_add_alpha_channel(true);
            let mut d = zune_png::PngDecoder::new_with_options(zune_core::bytestream::ZCursor::new(&c.input), opts);
            let pix = d.decode_raw().ok()?;
            let (dw, dh) = d.dimensions()?;
            let n = pix.len() / (dw * dh);
            Some(raw(dw as u32, dh as u32, n as u8, pix))
        }
        ("png", "decode") => {
            let mut d = png::Decoder::new(Cursor::new(&c.input));
            d.set_transformations(png::Transformations::normalize_to_color8() | png::Transformations::ALPHA);
            let mut r = d.read_info().ok()?;
            let mut buf = vec![0; r.output_buffer_size()?];
            let info = r.next_frame(&mut buf).ok()?;
            buf.truncate(info.buffer_size());
            let n = info.color_type.samples() as u8;
            Some(raw(info.width, info.height, n, buf))
        }
        ("png", "encode") => {
            let mut out = Vec::new();
            {
                let mut e = png::Encoder::new(&mut out, w, h);
                e.set_color(if ch == 4 { png::ColorType::Rgba } else { png::ColorType::Rgb });
                e.set_depth(png::BitDepth::Eight);
                let mut wr = e.write_header().ok()?;
                wr.write_image_data(&c.input).ok()?;
            }
            Some(out)
        }
        ("jpeg-encoder", "encode") => {
            let mut out = Vec::new();
            let mut e = jpeg_encoder::Encoder::new(&mut out, c.get("q") as u8);
            e.set_sampling_factor(jpeg_encoder::SamplingFactor::R_4_2_0);
            let t = if ch == 4 { jpeg_encoder::ColorType::Rgba } else { jpeg_encoder::ColorType::Rgb };
            e.encode(&c.input, w as u16, h as u16, t).ok()?;
            Some(out)
        }
        ("image-webp", "decode") => {
            let mut d = image_webp::WebPDecoder::new(Cursor::new(&c.input)).ok()?;
            let (dw, dh) = d.dimensions();
            let n = if d.has_alpha() { 4 } else { 3 };
            let mut buf = vec![0; d.output_buffer_size()?];
            d.read_image(&mut buf).ok()?;
            Some(raw(dw, dh, n, buf))
        }
        ("image-webp", "encode") => {
            let mut out = Vec::new();
            let mut e = image_webp::WebPEncoder::new(&mut out);
            let mut p = image_webp::EncoderParams::default();
            if c.get("lossless") == 0 {
                p.use_lossy = true;
                p.lossy_quality = c.get("q") as u8;
            }
            e.set_params(p);
            let t = if ch == 4 { image_webp::ColorType::Rgba8 } else { image_webp::ColorType::Rgb8 };
            e.encode(&c.input, w, h, t).ok()?;
            Some(out)
        }
        ("ravif", "encode") => {
            let px: Vec<ravif::RGBA8> = if ch == 4 {
                c.input.chunks_exact(4).map(|p| ravif::RGBA8::new(p[0], p[1], p[2], p[3])).collect()
            } else {
                c.input.chunks_exact(3).map(|p| ravif::RGBA8::new(p[0], p[1], p[2], 255)).collect()
            };
            let e = ravif::Encoder::new().with_quality(c.get("q") as f32).with_speed(6);
            let r = e.encode_rgba(ravif::Img::new(&px[..], w as usize, h as usize)).ok()?;
            Some(r.avif_file)
        }
        ("fast_image_resize", "resize") => {
            use fast_image_resize as fr;
            let src = fr::images::Image::from_vec_u8(w, h, c.input.clone(), fr::PixelType::U8x4).ok()?;
            let (ow, oh) = (c.get("ow"), c.get("oh"));
            let mut dst = fr::images::Image::new(ow, oh, fr::PixelType::U8x4);
            let alg = match c.s("filter") {
                "nearest" => fr::ResizeAlg::Nearest,
                "linear" => fr::ResizeAlg::Convolution(fr::FilterType::Bilinear),
                "catmull-rom" => fr::ResizeAlg::Convolution(fr::FilterType::CatmullRom),
                _ => fr::ResizeAlg::Convolution(fr::FilterType::Lanczos3),
            };
            fr::Resizer::new().resize(&src, &mut dst, &fr::ResizeOptions::new().resize_alg(alg)).ok()?;
            Some(raw(ow, oh, 4, dst.into_vec()))
        }
        ("resvg", "svg") => {
            let mut opt = resvg::usvg::Options::default();
            let db = font.clone()?;
            opt.font_family = db.faces().next()?.families[0].0.clone();
            opt.fontdb = db;
            opt.image_href_resolver.resolve_string = Box::new(|_, _| None);
            let tree = resvg::usvg::Tree::from_data(&c.input, &opt).ok()?;
            let (ow, oh) = (c.get("ow"), c.get("oh"));
            let mut pm = resvg::tiny_skia::Pixmap::new(ow, oh)?;
            let s = tree.size();
            let t = resvg::tiny_skia::Transform::from_scale(ow as f32 / s.width(), oh as f32 / s.height());
            resvg::render(&tree, t, &mut pm.as_mut());
            Some(raw(ow, oh, 4, pm.take_demultiplied()))
        }
        ("moxcms", "icc") => {
            let src = moxcms::ColorProfile::new_from_slice(&std::fs::read(c.s("src")).ok()?).ok()?;
            let dst = moxcms::ColorProfile::new_from_slice(&std::fs::read(c.s("dst")).ok()?).ok()?;
            let gray = c.s("gray") == "1";
            let out_layout = if gray { moxcms::Layout::GrayAlpha } else { moxcms::Layout::Rgba };
            let opts = moxcms::TransformOptions { rendering_intent: moxcms::RenderingIntent::RelativeColorimetric, ..Default::default() };
            let t = src.create_transform_8bit(moxcms::Layout::Rgba, &dst, out_layout, opts).ok()?;
            let mut out = vec![0u8; (w * h) as usize * if gray { 2 } else { 4 }];
            t.transform(&c.input, &mut out).ok()?;
            Some(raw(w, h, if gray { 2 } else { 4 }, out))
        }
        ("tiff", "tiff") => {
            let mut pages = Vec::new();
            if c.s("src") == "tiff" {
                let mut d = tiff::decoder::Decoder::new(Cursor::new(&c.input)).ok()?;
                loop {
                    let reduced = d.get_tag_u32(tiff::tags::Tag::NewSubfileType).map(|v| v & 1 == 1).unwrap_or(false);
                    if !reduced {
                        let (pw, ph) = d.dimensions().ok()?;
                        let n = match d.colortype().ok()? {
                            tiff::ColorType::Gray(8) => 1,
                            tiff::ColorType::GrayA(8) => 2,
                            tiff::ColorType::RGB(8) => 3,
                            tiff::ColorType::RGBA(8) => 4,
                            _ => return None,
                        };
                        let tiff::decoder::DecodingResult::U8(pix) = d.read_image().ok()? else { return None };
                        pages.push((pw, ph, n, pix));
                    }
                    if !d.more_images() {
                        break;
                    }
                    d.next_image().ok()?;
                }
                if !c.s("pages").is_empty() {
                    let all = std::mem::take(&mut pages);
                    for i in c.s("pages").split(',') {
                        pages.push(all.get(i.parse::<usize>().ok()?.checked_sub(1)?)?.clone());
                    }
                }
            } else {
                let mut b = &c.input[..];
                while b.len() > 13 {
                    let (pw, ph, n) = (u32::from_le_bytes(b[4..8].try_into().ok()?), u32::from_le_bytes(b[8..12].try_into().ok()?), b[12]);
                    let end = 13 + (pw * ph) as usize * n as usize;
                    pages.push((pw, ph, n, b[13..end].to_vec()));
                    b = &b[end..];
                }
            }
            if c.s("enc") != "1" {
                return Some(pages.into_iter().flat_map(|(pw, ph, n, pix)| raw(pw, ph, n, pix)).collect());
            }
            let mut out = Cursor::new(Vec::new());
            {
                use tiff::encoder::{colortype, compression::DeflateLevel, Compression, Predictor, TiffEncoder};
                let mut e = TiffEncoder::new(&mut out).ok()?.with_compression(Compression::Deflate(DeflateLevel::Balanced)).with_predictor(Predictor::Horizontal);
                for (pw, ph, n, pix) in &pages {
                    match n {
                        1 => e.write_image::<colortype::Gray8>(*pw, *ph, pix).ok()?,
                        3 => e.write_image::<colortype::RGB8>(*pw, *ph, pix).ok()?,
                        4 => e.write_image::<colortype::RGBA8>(*pw, *ph, pix).ok()?,
                        _ => return None,
                    }
                }
            }
            Some(out.into_inner())
        }
        ("little_exif", "exif") => {
            use little_exif::{exif_tag::ExifTag, ifd::ExifTagGroup, metadata::Metadata};
            let ft = little_exif_type(c.s("fmt"));
            let mut md = Metadata::new_from_vec(&c.input, ft).ok()?;
            if c.s("edit") == "1" {
                md.set_tag(ExifTag::Artist("Ada".to_string()));
                md.remove_tag(ExifTag::Make(String::new()));
                let mut out = c.input.clone();
                md.write_to_vec(&mut out, little_exif_type(c.s("fmt"))).ok()?;
                return Some(out);
            }
            let endian = md.get_endian();
            let le = matches!(endian, little_exif::endian::Endian::Little);
            let mut tags = Vec::new();
            for d in md.get_ifds() {
                let ifd = match (d.get_ifd_type(), d.get_generic_ifd_nr()) {
                    (ExifTagGroup::GENERIC, 0) => "ifd0",
                    (ExifTagGroup::GENERIC, _) => "ifd1",
                    (ExifTagGroup::EXIF, _) => "exif",
                    (ExifTagGroup::GPS, _) => "gps",
                    (ExifTagGroup::INTEROP, _) => "interop",
                };
                for t in d.get_tags() {
                    let code = t.format().as_u16();
                    tags.push((ifd.to_string(), t.as_u16(), code, exif_value(code, &t.value_as_u8_vec(&endian), le)));
                }
            }
            Some(exif_lines(tags.into_iter()))
        }
        ("kamadak-exif", "exif") => {
            if c.s("edit") == "1" {
                return None;
            }
            let x = exif::Reader::new().read_from_container(&mut Cursor::new(&c.input)).ok()?;
            let tags = x.fields().map(|f| {
                let ifd = match (f.tag.context(), f.ifd_num.index()) {
                    (exif::Context::Tiff, 0) => "ifd0",
                    (exif::Context::Tiff, _) => "ifd1",
                    (exif::Context::Exif, _) => "exif",
                    (exif::Context::Gps, _) => "gps",
                    _ => "interop",
                };
                let (t, v) = match &f.value {
                    exif::Value::Byte(b) => (1, b.iter().map(|v| format!("{v:02x}")).collect()),
                    exif::Value::Ascii(a) => (2, a.first().map(|s| String::from_utf8_lossy(s).into_owned()).unwrap_or_default()),
                    exif::Value::Short(v) => (3, v.iter().map(u16::to_string).collect::<Vec<_>>().join(" ")),
                    exif::Value::Long(v) => (4, v.iter().map(u32::to_string).collect::<Vec<_>>().join(" ")),
                    exif::Value::Rational(v) => (5, v.iter().map(|r| format!("{}/{}", r.num, r.denom)).collect::<Vec<_>>().join(" ")),
                    exif::Value::SByte(v) => (6, v.iter().map(|v| format!("{:02x}", *v as u8)).collect()),
                    exif::Value::Undefined(b, _) => (7, b.iter().map(|v| format!("{v:02x}")).collect()),
                    exif::Value::SShort(v) => (8, v.iter().map(i16::to_string).collect::<Vec<_>>().join(" ")),
                    exif::Value::SLong(v) => (9, v.iter().map(i32::to_string).collect::<Vec<_>>().join(" ")),
                    exif::Value::SRational(v) => (10, v.iter().map(|r| format!("{}/{}", r.num, r.denom)).collect::<Vec<_>>().join(" ")),
                    exif::Value::Float(v) => (11, v.iter().map(f32::to_string).collect::<Vec<_>>().join(" ")),
                    exif::Value::Double(v) => (12, v.iter().map(f64::to_string).collect::<Vec<_>>().join(" ")),
                    _ => (0, String::new()),
                };
                (ifd.to_string(), f.tag.number(), t, v)
            });
            Some(exif_lines(tags))
        }
        ("imageproc", "watermark") => imageproc_watermark(c, w, h).map(|px| raw(w, h, 4, px)),
        ("qcms", "icc") => {
            let src = qcms::Profile::new_from_slice(&std::fs::read(c.s("src")).ok()?, false)?;
            let dst = qcms::Profile::new_from_slice(&std::fs::read(c.s("dst")).ok()?, false)?;
            let gray = c.s("gray") == "1";
            let out_ty = if gray { qcms::DataType::GrayA8 } else { qcms::DataType::RGBA8 };
            let t = qcms::Transform::new_to(&src, &dst, qcms::DataType::RGBA8, out_ty, qcms::Intent::RelativeColorimetric)?;
            let mut out = vec![0u8; (w * h) as usize * if gray { 2 } else { 4 }];
            t.convert(&c.input, &mut out);
            Some(raw(w, h, if gray { 2 } else { 4 }, out))
        }
        _ => None,
    }
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    let (cand, dir) = (&args[1], &args[2]);
    let mut cases = Vec::new();
    for n in 0.. {
        let Ok(text) = std::fs::read_to_string(format!("{dir}/{n}.case")) else { break };
        let p = text.split_whitespace().filter_map(|kv| kv.split_once('=')).map(|(k, v)| (k.to_string(), v.to_string())).collect();
        cases.push(Case { p, input: std::fs::read(format!("{dir}/{n}.in")).unwrap() });
    }
    let font = cases.iter().find_map(|c| c.p.get("font")).map(|path| {
        let mut db = resvg::usvg::fontdb::Database::new();
        db.load_font_data(std::fs::read(path).unwrap());
        let f = db.faces().next().unwrap().families[0].0.clone();
        db.set_serif_family(f.clone());
        db.set_sans_serif_family(f.clone());
        db.set_monospace_family(f.clone());
        db.set_cursive_family(f.clone());
        db.set_fantasy_family(f);
        std::sync::Arc::new(db)
    });
    let mem = std::env::var("GEARBENCH_MEM").as_deref() == Ok("1");
    let before = LIVE.load(Ordering::Relaxed);
    if mem {
        for _ in 0..100 {
            for c in &cases {
                run(cand, c, &font);
            }
        }
        println!("mem {}", LIVE.load(Ordering::Relaxed).saturating_sub(before));
    }
    let mut allocated = 0;
    for (n, c) in cases.iter().enumerate() {
        let a = ALLOCATED.load(Ordering::Relaxed);
        let out = run(cand, c, &font).unwrap_or_default();
        allocated += ALLOCATED.load(Ordering::Relaxed) - a - out.len();
        std::fs::write(format!("{dir}/{n}.out"), out).unwrap();
    }
    let count: usize = std::env::var("GEARBENCH_COUNT").ok().and_then(|v| v.parse().ok()).unwrap_or(5);
    for _ in 0..count {
        let (mut n, wall0, cpu0) = (0, Instant::now(), cpu_ns());
        while wall0.elapsed().as_nanos() < 1_000_000_000 {
            for c in &cases {
                std::hint::black_box(run(cand, c, &font));
            }
            n += cases.len();
        }
        let (wall, cpu) = (wall0.elapsed().as_nanos(), cpu_ns() - cpu0);
        println!("value {} {} {}", wall / n as u128, cpu / n as u128, allocated / cases.len());
    }
}
