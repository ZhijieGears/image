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

fn run(cand: &str, c: &Case) -> Option<Vec<u8>> {
    let (w, h, ch) = (c.get("w"), c.get("h"), c.get("ch"));
    match (cand, c.s("op")) {
        ("zune-jpeg", "decode") => {
            let opts = zune_core::options::DecoderOptions::default().jpeg_set_out_colorspace(zune_core::colorspace::ColorSpace::RGBA);
            let mut d = zune_jpeg::JpegDecoder::new_with_options(zune_core::bytestream::ZCursor::new(&c.input), opts);
            let pix = d.decode().ok()?;
            let (dw, dh) = d.dimensions()?;
            Some(raw(dw as u32, dh as u32, 4, pix))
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
    let mem = std::env::var("GEARBENCH_MEM").as_deref() == Ok("1");
    let before = LIVE.load(Ordering::Relaxed);
    if mem {
        for _ in 0..100 {
            for c in &cases {
                run(cand, c);
            }
        }
        println!("mem {}", LIVE.load(Ordering::Relaxed) as i64 - before as i64);
    }
    let mut allocated: i64 = 0;
    for (n, c) in cases.iter().enumerate() {
        let a = ALLOCATED.load(Ordering::Relaxed);
        let out = run(cand, c).unwrap_or_default();
        allocated += ALLOCATED.load(Ordering::Relaxed) as i64 - a as i64 - out.len() as i64;
        std::fs::write(format!("{dir}/{n}.out"), out).unwrap();
    }
    let count: usize = std::env::var("GEARBENCH_COUNT").ok().and_then(|v| v.parse().ok()).unwrap_or(5);
    for _ in 0..count {
        let (mut n, wall0, cpu0) = (0, Instant::now(), cpu_ns());
        while wall0.elapsed().as_nanos() < 1_000_000_000 {
            for c in &cases {
                std::hint::black_box(run(cand, c));
            }
            n += cases.len();
        }
        let (wall, cpu) = (wall0.elapsed().as_nanos(), cpu_ns() - cpu0);
        println!("value {} {} {}", wall / n as u128, cpu / n as u128, allocated / cases.len() as i64);
    }
}
