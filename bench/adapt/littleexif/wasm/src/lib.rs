// The C ABI little_exif.wasm exports to bench/adapt/littleexif (wasm32-wasip1 reactor, little_exif 0.6.23): lx_alloc
// and lx_free manage buffers in linear memory; lx_run reads a file's Exif as sorted "ifd\ttag\ttype\tvalue" lines
// (the notation of bench/native/rust), or with edit sets Artist to "Ada", removes Make and returns the written file.
use little_exif::{endian::Endian, exif_tag::ExifTag, filetype::FileExtension, ifd::ExifTagGroup, metadata::Metadata};

#[unsafe(no_mangle)]
pub extern "C" fn lx_alloc(len: u32) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len as usize);
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

#[unsafe(no_mangle)]
pub extern "C" fn lx_free(p: *mut u8, len: u32) {
    drop(unsafe { Vec::from_raw_parts(p, 0, len as usize) });
}

/// fmt: 0 JPEG, 1 PNG, 2 WebP. Returns the result (freed by the caller with lx_free and the length written to
/// out_len), or null when little_exif refuses the file.
#[unsafe(no_mangle)]
pub extern "C" fn lx_run(input: *const u8, len: u32, fmt: u32, edit: u32, out_len: *mut u32) -> *mut u8 {
    let input = unsafe { std::slice::from_raw_parts(input, len as usize) };
    let Some(out) = run(input, fmt, edit == 1) else { return std::ptr::null_mut() };
    let out = out.into_boxed_slice();
    unsafe { *out_len = out.len() as u32 };
    Box::into_raw(out) as *mut u8
}

fn file_type(fmt: u32) -> FileExtension {
    match fmt {
        1 => FileExtension::PNG { as_zTXt_chunk: false },
        2 => FileExtension::WEBP,
        _ => FileExtension::JPEG,
    }
}

fn run(input: &[u8], fmt: u32, edit: bool) -> Option<Vec<u8>> {
    let mut md = Metadata::new_from_vec(&input.to_vec(), file_type(fmt)).ok()?;
    if edit {
        md.set_tag(ExifTag::Artist("Ada".to_string()));
        md.remove_tag(ExifTag::Make(String::new()));
        let mut out = input.to_vec();
        md.write_to_vec(&mut out, file_type(fmt)).ok()?;
        return Some(out);
    }
    let endian = md.get_endian();
    let le = matches!(endian, Endian::Little);
    let mut lines = Vec::new();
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
            let tag = t.as_u16();
            if pointer(ifd, tag) || type_name(code).is_empty() {
                continue;
            }
            lines.push(format!("{ifd}\t{tag}\t{}\t{}", type_name(code), exif_value(code, &t.value_as_u8_vec(&endian), le)));
        }
    }
    lines.sort();
    Some(lines.join("\n").into_bytes())
}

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
