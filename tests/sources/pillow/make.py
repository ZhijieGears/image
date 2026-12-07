# make.py writes the Pillow vectors tests/sources/pillow/*.json, from which go run ./tests/make writes tests/cases
# (launchpad docs/platform/gears.md section 2.4: a reference in another runtime is kept as its output). Every input is
# made here with Pillow 12.1.1 (its PyPI wheel, with
# libjpeg-turbo 3.1.3, libwebp 1.6.0, libavif 1.3.0, libtiff 4.7.1 and Little CMS 2.17) and pillow-heif 1.8.1 (libheif
# 1.23.6 with x265 and libde265), and every expected image is computed here by Pillow or numpy, never by the Gear.
# Run from the repository root:  python -I tests/sources/pillow/make.py  (in a virtual environment with pillow==12.1.1,
# pillow-heif==1.8.1 and numpy).
import base64
import io
import json
import struct
import sys
import zlib

import numpy as np
import pillow_heif
from PIL import Image, ImageCms, ImageDraw, ImageFilter, ImageOps
from PIL.TiffImagePlugin import IFDRational

pillow_heif.register_heif_opener()
OUT = "tests/sources/pillow"


def b64(b):
    return base64.b64encode(b).decode()


def pattern(w, h, alpha=False, seed=0):
    """A test picture: two gradients, three blocks of pure colour, a diagonal line; alpha a radial ramp."""
    y, x = np.mgrid[0:h, 0:w]
    r = (x * 255 // max(1, w - 1)).astype(np.uint8)
    g = (y * 255 // max(1, h - 1)).astype(np.uint8)
    b = ((x + y + seed * 37) * 255 // max(1, w + h - 2) % 256).astype(np.uint8)
    img = np.stack([r, g, b], axis=-1)
    img[h // 4 : h // 2, w // 8 : w // 3] = [220, 30, 40]
    img[h // 2 : 3 * h // 4, w // 2 : 2 * w // 3] = [20, 180, 60]
    img[h // 8 : h // 3, 2 * w // 3 : 7 * w // 8] = [250, 250, 250]
    for i in range(min(w, h)):
        img[i * h // min(w, h) if h > w else i, i * w // min(w, h) if w > h else i] = [0, 0, 0]
    if alpha:
        d = np.sqrt((x - w / 2) ** 2 + (y - h / 2) ** 2)
        a = np.clip(255 - d * 255 / (max(w, h) / 1.5), 0, 255).astype(np.uint8)
        img = np.concatenate([img, a[..., None]], axis=-1)
        return Image.fromarray(img, "RGBA")
    return Image.fromarray(img, "RGB")


def photo(w, h, alpha=False, seed=0):
    """The test picture softened like a photograph (Gaussian blur, radius 1.2), for lossy codecs: 4:2:0 chroma and
    the different chroma upsampling of decoders make sharp synthetic edges differ far more than real pictures do."""
    im = pattern(w, h, alpha, seed)
    return im.filter(ImageFilter.GaussianBlur(1.2))


def save(im, fmt, **kw):
    buf = io.BytesIO()
    im.save(buf, fmt, **kw)
    return buf.getvalue()


def png_ref(im):
    """The expected pixels as a PNG: RGBA, or RGB when opaque."""
    if im.mode not in ("RGB", "RGBA"):
        im = im.convert("RGBA" if "A" in im.mode or im.mode == "P" else "RGB")
    if im.mode == "RGBA" and im.getextrema()[3] == (255, 255):
        im = im.convert("RGB")
    return b64(save(im, "PNG"))


def icc_version(p):
    return f"{p[8]}.{p[9] >> 4}.{p[9] & 15}"


def like_reference(fmt, file, source, transform=lambda im: im):
    """For a lossy file: the source pixels are expected, at least as faithfully as the reference decoder (Pillow's
    library for the format) reproduces them, less 1 dB; decoders differ in IDCT rounding and chroma upsampling."""
    ref = psnr(transform(decode(file).convert("RGB")), transform(source.convert("RGB")))
    return expect(fmt, transform(source), min_psnr=float(np.floor((ref - 1) * 10) / 10))


def scans_only(e):
    """For a file rewritten without touching its pixels: the scans are compared, not decoded pixels."""
    return {k: v for k, v in e.items() if k not in ("ref", "max_diff", "min_psnr")} | {"same_scans": True}


def expect(fmt, im, max_diff=0, min_psnr=None, pages=None):
    e = {"format": fmt, "width": im.width, "height": im.height, "ref": png_ref(im)}
    if min_psnr is not None:
        e["min_psnr"] = min_psnr
    else:
        e["max_diff"] = max_diff
    if pages:
        e["pages"] = pages
    return e


def decode(b):
    im = Image.open(io.BytesIO(b))
    im.load()
    return im


def resample(name):
    return {"lanczos3": Image.LANCZOS, "catmull-rom": Image.BICUBIC, "linear": Image.BILINEAR, "nearest": Image.NEAREST}[name]


def resize(im, w, h, f="lanczos3"):
    return im.resize((w, h), resample(f))


REFERENCE = {
    "name": "Pillow",
    "version": "12.1.1",
    "runtime": f"CPython {sys.version.split()[0]}, numpy {np.__version__}, pillow-heif {pillow_heif.__version__}",
    "settings": "tests/sources/pillow/make.py: inputs written and expected images computed with Pillow (its PyPI wheel), "
                "colour conversions with numpy from the standards' primaries and curves, HEIC with pillow-heif",
}


def write(name, operation, note, cases):
    with open(f"{OUT}/{name}.json", "w") as f:
        json.dump({"reference": REFERENCE, "operation": operation, "note": note, "cases": cases}, f, indent=1, sort_keys=True)
        f.write("\n")


def ok(value, note, params=None, **result):
    c = {"value": b64(value) if isinstance(value, bytes) else value, "note": note, "valid": True, "problems": []}
    if params:
        c["params"] = params
    c.update(result)
    return c


def bad(value, note, problem, params=None, **result):
    c = {"value": b64(value) if isinstance(value, bytes) else value, "note": note, "valid": False, "problems": [problem]}
    if params:
        c["params"] = params
    c.update(result)
    return c


def png_chunk(kind, body):
    return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", zlib.crc32(kind + body) & 0xFFFFFFFF)


def png_bomb(w, h):
    """A valid PNG header declaring w×h and one tiny IDAT: a decompression bomb by its declared size."""
    ihdr = struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + png_chunk(b"IHDR", ihdr) + png_chunk(b"IDAT", zlib.compress(b"\x00" * 16)) + png_chunk(b"IEND", b"")


def webp_bomb():
    """A lossless WebP header declaring 16383×16383 (268 megapixels) with almost no data."""
    v = (16383 - 1) | ((16383 - 1) << 14)
    body = b"\x2f" + struct.pack("<I", v) + b"\x00" * 8
    chunk = b"VP8L" + struct.pack("<I", len(body)) + body
    return b"RIFF" + struct.pack("<I", 4 + len(chunk)) + b"WEBP" + chunk


def tiff_pages(n, w=4, h=4):
    """A little-endian TIFF with n pages of w×h grey pixels, all sharing one strip."""
    strip = bytes([128] * (w * h))
    out = bytearray(b"II*\x00" + struct.pack("<I", 8 + len(strip)) + strip)
    entries = [(256, 4, 1, w), (257, 4, 1, h), (258, 3, 1, 8), (259, 3, 1, 1), (262, 3, 1, 1), (273, 4, 1, 8),
               (277, 3, 1, 1), (278, 4, 1, h), (279, 4, 1, len(strip))]
    for i in range(n):
        start = len(out)
        nxt = start + 2 + 12 * len(entries) + 4 if i < n - 1 else 0
        out += struct.pack("<H", len(entries))
        for tag, typ, cnt, val in entries:
            out += struct.pack("<HHI", tag, typ, cnt) + (struct.pack("<HH", val, 0) if typ == 3 else struct.pack("<I", val))
        out += struct.pack("<I", nxt)
    return bytes(out)


def tiff_chain(next_of_last, first=None):
    """One 4×4 grey page whose IFD links to next_of_last (its own offset makes a loop, a number past the end a broken
    chain); first, when given, is the offset of the first IFD in the header instead."""
    b = bytearray(tiff_pages(1))
    ifd = struct.unpack_from("<I", b, 4)[0]
    n = struct.unpack_from("<H", b, ifd)[0]
    struct.pack_into("<I", b, ifd + 2 + 12 * n, ifd if next_of_last == "self" else next_of_last)
    if first is not None:
        struct.pack_into("<I", b, 4, first)
    return bytes(b)


def boxes(b, start, end):
    """The ISO base media file format boxes (ISO/IEC 14496-12 section 4.2) in b[start:end]: (type, start, body start, end)."""
    out = []
    while start + 8 <= end:
        size, typ = struct.unpack(">I4s", b[start : start + 8])
        out.append((typ, start, start + 8, start + size))
        start += size
    return out


def unknown_essential(avif, prop=b"pixi"):
    """The AVIF with the property prop of its items renamed to a type no reader knows and marked essential: a reader
    must not process an item with an essential property it does not understand (ISO/IEC 23008-12, ItemPropertyAssociation)."""
    b = bytearray(avif)
    meta = next(x for x in boxes(b, 0, len(b)) if x[0] == b"meta")
    iprp = next(x for x in boxes(b, meta[2] + 4, meta[3]) if x[0] == b"iprp")
    inner = boxes(b, iprp[2], iprp[3])
    ipco = next(x for x in inner if x[0] == b"ipco")
    ipma = next(x for x in inner if x[0] == b"ipma")
    props = boxes(b, ipco[2], ipco[3])
    index = next(i + 1 for i, x in enumerate(props) if x[0] == prop)
    b[props[index - 1][1] + 4 : props[index - 1][1] + 8] = b"zzzz"
    version, flags = b[ipma[2]], int.from_bytes(b[ipma[2] + 1 : ipma[2] + 4], "big")
    at = ipma[2] + 4
    count = int.from_bytes(b[at : at + 4], "big")
    at += 4
    for _ in range(count):
        at += 4 if version >= 1 else 2
        n = b[at]
        at += 1
        for _ in range(n):
            if flags & 1:
                if int.from_bytes(b[at : at + 2], "big") & 0x7FFF == index:
                    b[at] |= 0x80
                at += 2
            else:
                if b[at] & 0x7F == index:
                    b[at] |= 0x80
                at += 1
    return bytes(b)


def dng(preview_jpeg, pw, ph, orientation=1, jpg_from_raw=None, tail=False, preview_len=None, preview_compression=7,
        raw_jpeg=None, raw_photometric=32803, jpg_from_raw_type=7, preview_counts=None):
    """A minimal DNG 1.4 file: IFD0 is a reduced-resolution 8×8 RGB thumbnail with a SubIFD holding a 16×16 CFA image
    (PhotometricInterpretation 32803), and the preview JPEG as a second SubIFD (NewSubfileType 1, Compression 7).
    jpg_from_raw adds a second JPEG in IFD0's JpgFromRaw tag 0x002E (https://exiftool.org/TagNames/PanasonicRaw.html);
    tail puts the preview's bytes at the very end of the file; preview_len overrides its StripByteCounts, preview_counts
    replaces them with a list; preview_compression 6 marks the preview old-style JPEG (TIFF 6.0 section 22); raw_jpeg
    makes the raw image a JPEG-compressed strip (Compression 7) with raw_photometric, CFA 32803 or LinearRaw 34892
    (DNG 1.4 section 4)."""
    le = "<"
    thumb = bytes([90] * (8 * 8 * 3))
    cfa = bytes(range(256)) * 2  # 16×16 at 16 bits
    blobs = bytearray()
    base = 8

    def put(b):
        nonlocal blobs
        off = base + len(blobs)
        blobs += b
        if len(blobs) % 2:
            blobs += b"\x00"
        return off

    thumb_at, cfa_at = put(thumb), put(raw_jpeg if raw_jpeg else cfa)
    jpg_at = None if tail else put(preview_jpeg)

    def build(entries, at):
        entries = sorted(entries)
        head = bytearray(struct.pack(le + "H", len(entries)))
        extra = bytearray()
        data_at = at + 2 + 12 * len(entries) + 4
        for tag, typ, vals in entries:
            fmt = {1: "B", 2: "B", 3: "H", 4: "I", 5: "II", 7: "B"}[typ]
            if typ == 5:
                raw = b"".join(struct.pack(le + "II", *v) for v in vals)
            else:
                raw = b"".join(struct.pack(le + fmt, v) for v in vals)
            cnt = len(vals)
            if len(raw) <= 4:
                head += struct.pack(le + "HHI", tag, typ, cnt) + raw.ljust(4, b"\x00")
            else:
                head += struct.pack(le + "HHI", tag, typ, cnt) + struct.pack(le + "I", data_at + len(extra))
                extra += raw
                if len(extra) % 2:
                    extra += b"\x00"
        head += struct.pack(le + "I", 0)
        return bytes(head + extra)

    start = base + len(blobs)
    raw_entries = [(254, 4, [0]), (256, 4, [16]), (257, 4, [16]), (258, 3, [16]), (259, 3, [7 if raw_jpeg else 1]),
                   (262, 3, [raw_photometric]), (273, 4, [cfa_at]), (277, 3, [1]), (278, 4, [16]),
                   (279, 4, [len(raw_jpeg) if raw_jpeg else len(cfa)]), (33421, 3, [2, 2]), (33422, 1, [0, 1, 1, 2])]

    def layout(jpg_at):
        prev_entries = [(254, 4, [1]), (256, 4, [pw]), (257, 4, [ph]), (258, 3, [8, 8, 8]), (259, 3, [preview_compression]),
                        (262, 3, [6]), (273, 4, [jpg_at]), (277, 3, [3]), (278, 4, [ph]), (279, 4, preview_counts or [preview_len or len(preview_jpeg)])]
        raw_ifd = build(raw_entries, start)
        prev_at = start + len(raw_ifd)
        prev_ifd = build(prev_entries, prev_at)
        ifd0_at = prev_at + len(prev_ifd)
        ifd0_entries = [(254, 4, [1]), (256, 4, [8]), (257, 4, [8]), (258, 3, [8, 8, 8]), (259, 3, [1]), (262, 3, [2]),
                        (271, 2, list(b"Gear\x00")), (273, 4, [thumb_at]), (274, 3, [orientation]), (277, 3, [3]),
                        (278, 4, [8]), (279, 4, [len(thumb)]), (330, 4, [start, prev_at]), (50706, 1, [1, 4, 0, 0])]
        if jpg_from_raw:
            ifd0_entries.append((0x002E, jpg_from_raw_type, list(jpg_from_raw)))
        ifd0 = build(ifd0_entries, ifd0_at)
        return b"II*\x00" + struct.pack(le + "I", ifd0_at) + bytes(blobs) + raw_ifd + prev_ifd + ifd0

    if not tail:
        return layout(jpg_at)
    return layout(len(layout(0))) + preview_jpeg


def exif_bytes(orientation=None, gps=False, extra=True):
    ex = Image.Exif()
    if extra:
        ex[0x010F] = "GearCam"
        ex[0x0110] = "Model 1"
        ex[0x0131] = "make_cases.py"
    if orientation:
        ex[0x0112] = orientation
    if extra:
        sub = ex.get_ifd(0x8769)
        sub[0x9003] = "2026:12:05 10:20:30"
        sub[0x829A] = IFDRational(1, 125)
        sub[0x8827] = 200
    if gps:
        g = ex.get_ifd(0x8825)
        g[1] = "N"
        g[2] = (IFDRational(31, 1), IFDRational(13, 1), IFDRational(30, 1))
        g[3] = "E"
        g[4] = (IFDRational(121, 1), IFDRational(28, 1), IFDRational(12, 1))
        g[5] = b"\x00"
        g[6] = IFDRational(25, 2)
    return ex.tobytes()


XMP = (b'<?xpacket begin="\xef\xbb\xbf" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/">'
       b'<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description rdf:about="" '
       b'xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:creator><rdf:Seq><rdf:li>Gear</rdf:li></rdf:Seq>'
       b'</dc:creator></rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="w"?>')
def fixed_date(icc):
    # The header's creation date at bytes 24-35 and profile ID at 84-99; an ID of zeros means not computed
    # (ICC.1:2022 sections 7.2.1, 7.2.18).
    b = bytearray(icc)
    b[24:36] = struct.pack(">6H", 2026, 12, 5, 0, 0, 0)
    b[84:100] = bytes(16)
    return bytes(b)


SRGB = fixed_date(ImageCms.ImageCmsProfile(ImageCms.createProfile("sRGB")).tobytes())


def psnr(a, b):
    a, b = np.asarray(a, np.float64), np.asarray(b, np.float64)
    m = np.mean((a - b) ** 2)
    return 99 if m == 0 else 10 * np.log10(255**2 / m)



def svg_image(w, h, rects):
    """The raster of pixel-aligned opaque rectangles on a transparent canvas: what any renderer must draw exactly."""
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    for x, y, rw, rh, c in rects:
        d.rectangle([x, y, x + rw - 1, y + rh - 1], fill=c)
    return im


def svg_doc(body, w=40, h=30, extra=""):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="{w}" height="{h}"{extra}>'
            f'{body}</svg>').encode()


def svg_cases():
    rects = '<rect x="0" y="0" width="40" height="10" fill="#ff0000"/><rect x="10" y="10" width="20" height="20" fill="#0000ff"/>'
    want = svg_image(40, 30, [(0, 0, 40, 10, (255, 0, 0, 255)), (10, 10, 20, 20, (0, 0, 255, 255))])
    out = []
    out.append(ok(svg_doc(rects), "svg: pixel-aligned rectangles, exact", {"output": {"format": "png"}}, input="svg", images=[expect("png", want)]))
    out.append(ok(svg_doc(rects), "svg at scale 2: twice the size, exact", {"output": {"format": "png"}, "scale": 2}, input="svg",
                  images=[expect("png", want.resize((80, 60), Image.NEAREST))]))
    out.append(ok(svg_doc(rects, 20, 15, ' viewBox="0 0 40 30"'), "svg with a viewBox at half its size, exact", {"output": {"format": "png"}}, input="svg",
                  images=[expect("png", want.resize((20, 15), Image.NEAREST))]))
    text = svg_doc('<text x="2" y="20" font-family="Arial" font-size="16" fill="#000000">Hi</text>')
    out.append(ok(text, "svg text in a font the Gear does not have: set in Go Regular, drawn only inside its box", {"output": {"format": "png"}}, input="svg",
                  images=[dict(expect("png", Image.new("RGBA", (40, 30), (0, 0, 0, 0))), changed=[2, 4, 30, 24])]))
    blue = svg_image(40, 30, [(0, 0, 40, 30, (0, 0, 255, 255))])
    base = '<rect width="40" height="30" fill="#0000ff"/>'
    out.append(ok(svg_doc(base + '<image x="0" y="0" width="40" height="30" xlink:href="file:///etc/hostname"/>'
                          '<image x="0" y="0" width="40" height="30" href="https://example.com/a.png"/>'),
                  "svg referring to a local file and a URL: neither is fetched", {"output": {"format": "png"}}, input="svg", images=[expect("png", blue)]))
    out.append(ok(svg_doc(base + '<script>document.querySelector("rect").setAttribute("fill", "red")</script>'),
                  "svg with a script: not run", {"output": {"format": "png"}}, input="svg", images=[expect("png", blue)]))
    dot = b64(save(svg_image(4, 4, [(0, 0, 4, 4, (0, 255, 0, 255))]), "PNG"))
    out.append(ok(svg_doc(base + f'<image x="8" y="8" width="4" height="4" href="data:image/png;base64,{dot}"/>'),
                  "svg with an embedded png at its own size, exact", {"output": {"format": "png"}}, input="svg",
                  images=[expect("png", svg_image(40, 30, [(0, 0, 40, 30, (0, 0, 255, 255)), (8, 8, 4, 4, (0, 255, 0, 255))]))]))
    bomb = (b'<?xml version="1.0"?><!DOCTYPE svg [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]>'
            + svg_doc('<text x="0" y="20">&b;</text>'))
    out.append(bad(bomb, "svg with a document type declaration (entity expansion)", "unsafe", {"output": {"format": "png"}}, images=[]))
    out.append(bad(svg_doc(base, 100000, 100000), "svg declaring 100000×100000", "pixels", {"output": {"format": "png"}}, images=[]))
    out.append(bad(svg_doc(base, 1000, 1000), "svg at scale 100 over limits.side", "pixels", {"output": {"format": "png"}, "scale": 100}, images=[]))
    out.append(bad(b'<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect', "svg cut short", "corrupt", {"output": {"format": "png"}}, images=[]))
    return out

def convert_cases():
    rgb, rgba = pattern(48, 32), pattern(40, 30, alpha=True, seed=1)
    ph, pha = photo(48, 32), photo(40, 30, alpha=True, seed=1)
    cases = []
    cases.append(ok(save(ph, "PNG"), "png to jpeg at quality 90: the result is compared with the source", {"output": {"format": "jpeg", "quality": 90}},
                    input="png", images=[expect("jpeg", ph, min_psnr=30)]))
    cases.append(ok(save(rgba, "PNG"), "png with alpha to lossless webp: exact", {"output": {"format": "webp", "lossless": True}},
                    input="png", images=[expect("webp", rgba)]))
    j = save(ph, "JPEG", quality=95)
    cases.append(ok(j, "jpeg to png: against Pillow's (libjpeg-turbo) decoding of the same file", {"output": {"format": "png"}},
                    input="jpeg", images=[like_reference("png", j, ph)]))
    for label, kw in (("4:4:4", {"quality": 95, "subsampling": 0}), ("4:2:2", {"quality": 85, "subsampling": 1}),
                      ("progressive", {"quality": 80, "progressive": True})):
        jv = save(ph, "JPEG", **kw)
        cases.append(ok(jv, f"jpeg to png ({label}): against Pillow's (libjpeg-turbo) decoding", {"output": {"format": "png"}},
                        input="jpeg", images=[like_reference("png", jv, ph)]))
    gray = ph.convert("L")
    jg = save(gray, "JPEG", quality=90)
    cases.append(ok(jg, "jpeg to png (grayscale): against Pillow's (libjpeg-turbo) decoding", {"output": {"format": "png"}},
                    input="jpeg", images=[like_reference("png", jg, gray)]))
    w = save(ph, "WEBP", quality=90)
    cases.append(ok(w, "lossy webp to png: against libwebp 1.6.0's decoding", {"output": {"format": "png"}},
                    input="webp", images=[like_reference("png", w, ph)]))
    wa = save(pha, "WEBP", quality=80)
    cases.append(ok(wa, "lossy webp with alpha to png: against libwebp 1.6.0's decoding", {"output": {"format": "png"}},
                    input="webp", images=[like_reference("png", wa, pha)]))
    wl = save(rgba, "WEBP", lossless=True)
    cases.append(ok(wl, "lossless webp to png: exact", {"output": {"format": "png"}}, input="webp", images=[expect("png", rgba)]))
    a = save(ph, "AVIF", quality=90)
    cases.append(ok(a, "avif (libavif 1.3.0) to png: against libavif's decoding", {"output": {"format": "png"}},
                    input="avif", images=[like_reference("png", a, ph)]))
    cases.append(bad(unknown_essential(a), "avif whose item has an essential property of an unknown type: not decoded",
                     "unsupported", {"output": {"format": "png"}}, input="avif", images=[]))
    h = save(ph, "HEIF", quality=90)
    cases.append(ok(h, "heic (libheif 1.23.6, x265) to png: against libheif with libde265's decoding", {"output": {"format": "png"}},
                    input="heic", images=[like_reference("png", h, ph)]))
    pages = [pattern(24, 16, seed=1), pattern(16, 24, seed=2), pattern(20, 20, seed=3)]
    t = save(pages[0], "TIFF", save_all=True, append_images=pages[1:], compression="tiff_deflate")
    cases.append(ok(t, "three-page tiff (Deflate) to png: one image per page, exact", {"output": {"format": "png"}},
                    input="tiff", images=[expect("png", p) for p in pages]))
    cases.append(ok(t, "three-page tiff to tiff: one file with all three pages; the first page is compared", {"output": {"format": "tiff"}},
                    input="tiff", images=[expect("tiff", pages[0], pages=3)]))
    cases.append(ok(t, "page 2 only", {"output": {"format": "png"}, "pages": [2]}, input="tiff", images=[expect("png", pages[1])]))
    tl = save(pages[0], "TIFF", compression="tiff_lzw")
    cases.append(ok(tl, "tiff with LZW to bmp: exact", {"output": {"format": "bmp"}}, input="tiff", images=[expect("bmp", pages[0])]))
    bm = save(rgb, "BMP")
    cases.append(ok(bm, "24-bit bmp to png: exact", {"output": {"format": "png"}}, input="bmp", images=[expect("png", rgb)]))
    cases.append(ok(save(ph, "PNG"), "png to avif at quality 90", {"output": {"format": "avif", "quality": 90}},
                    input="png", images=[expect("avif", ph, min_psnr=30)]))
    cases.append(ok(save(ph, "PNG"), "png to heic at quality 90", {"output": {"format": "heic", "quality": 90}},
                    input="png", images=[expect("heic", ph, min_psnr=30)]))
    for f in ("avif", "heic"):
        cases.append(bad(save(ph, "PNG"), f"png to lossless {f}: unsupported, its codec stores YCbCr", "unsupported",
                         {"output": {"format": f, "lossless": True}}, input="png", images=[]))
    cases.append(ok(save(rgb, "PNG"), "png to tiff: exact", {"output": {"format": "tiff"}}, input="png", images=[expect("tiff", rgb)]))
    cases.append(ok(save(pha, "PNG"), "png with alpha to jpeg over the background", {"output": {"format": "jpeg", "quality": 95}, "background": "#000000"},
                    input="png", images=[expect("jpeg", Image.alpha_composite(Image.new("RGBA", pha.size, (0, 0, 0, 255)), pha).convert("RGB"), min_psnr=30)]))
    prevsrc = photo(32, 24, seed=4)
    prev = save(prevsrc, "JPEG", quality=92)
    cases.append(ok(dng(prev, 32, 24), "a DNG made by make_cases.py: its preview JPEG, decoded", {"output": {"format": "png"}},
                    input="raw", images=[like_reference("png", prev, prevsrc)]))
    cases.append(ok(dng(prev, 32, 24, orientation=6), "a DNG with orientation 6: the preview turned 90° clockwise", {"output": {"format": "png"}},
                    input="raw", images=[like_reference("png", prev, prevsrc, lambda im: im.transpose(Image.ROTATE_270))]))
    wide = save(photo(90, 4, seed=6), "JPEG", quality=92)
    cases.append(ok(dng(prev, 32, 24, jpg_from_raw=wide), "a DNG with a second JPEG of 90×4 in JpgFromRaw: the preview with the most pixels",
                    {"output": {"format": "png"}}, input="raw", images=[like_reference("png", prev, prevsrc)]))
    cases.append(ok(dng(prev, 32, 24, tail=True), "a DNG whose preview ends the file", {"output": {"format": "png"}},
                    input="raw", images=[like_reference("png", prev, prevsrc)]))
    cases.append(ok(dng(prev, 32, 24, preview_compression=6), "a DNG whose preview is old-style JPEG (Compression 6)",
                    {"output": {"format": "png"}}, input="raw", images=[like_reference("png", prev, prevsrc)]))
    big = save(photo(64, 48, seed=7), "JPEG", quality=92)
    for ph_, name in ((32803, "CFA"), (34892, "LinearRaw")):
        cases.append(ok(dng(prev, 32, 24, raw_jpeg=big, raw_photometric=ph_), f"a DNG whose {name} raw image is a larger JPEG strip: raw data, not a preview",
                        {"output": {"format": "png"}}, input="raw", images=[like_reference("png", prev, prevsrc)]))
    cases.append(ok(dng(prev, 32, 24, jpg_from_raw=big, jpg_from_raw_type=1), "a DNG with a larger JPEG in JpgFromRaw stored as BYTE: used like UNDEFINED",
                    {"output": {"format": "png"}}, input="raw", images=[like_reference("png", big, photo(64, 48, seed=7))]))
    same = save(photo(32, 24, seed=8), "JPEG", quality=92)
    cases.append(ok(dng(prev, 32, 24, jpg_from_raw=same), "a DNG with a second JPEG of the same 32×24 in JpgFromRaw: the first found, IFD0's before its SubIFDs",
                    {"output": {"format": "png"}}, input="raw", images=[like_reference("png", same, photo(32, 24, seed=8))]))
    cases.append(bad(dng(prev, 32, 24, preview_counts=[len(prev), 0]), "a DNG whose preview has one strip offset and two byte counts: no preview",
                     "unsupported", {"output": {"format": "png"}}, images=[]))
    cases.append(bad(dng(prev, 32, 24, preview_len=len(prev) + 4096), "a DNG whose preview runs past the end of the file: no preview",
                     "unsupported", {"output": {"format": "png"}}, images=[]))
    o6 = save(ph, "JPEG", quality=95, exif=exif_bytes(orientation=6))
    cases.append(ok(o6, "jpeg with EXIF orientation 6: turned 90° clockwise", {"output": {"format": "png"}},
                    input="jpeg", images=[like_reference("png", o6, ph, lambda im: im.transpose(Image.ROTATE_270))]))
    cases.append(ok(o6, "the same with auto_orient false: as stored", {"output": {"format": "png"}, "auto_orient": False},
                    input="jpeg", images=[like_reference("png", o6, ph)]))
    cases.append(bad(b"plain text, not an image", "not an image", "format", {"output": {"format": "png"}}, images=[]))
    cases.append(bad(save(rgb, "PNG")[:200], "png cut short", "corrupt", {"output": {"format": "png"}}, input="png", images=[]))
    cases.append(bad(png_bomb(70000, 70000), "png declaring 70000×70000", "pixels", {"output": {"format": "png"}}, images=[]))
    cases.append(bad(png_bomb(20000, 20000), "png declaring 20000×20000, over the 100000000 pixels", "pixels", {"output": {"format": "png"}}, images=[]))
    cases.append(bad(webp_bomb(), "webp declaring 16383×16383", "pixels", {"output": {"format": "png"}}, images=[]))
    cases.append(bad(tiff_pages(101), "tiff with 101 pages, over the 100", "pages", {"output": {"format": "png"}}, images=[]))
    cases.append(bad(t, "page 4 of three", "page", {"output": {"format": "png"}, "pages": [4]}, input="tiff", images=[]))
    grey = Image.new("L", (4, 4), 128)
    cases.append(ok(tiff_pages(100), "tiff with 100 pages, the limit: page 100", {"output": {"format": "png"}, "pages": [100]},
                    input="tiff", images=[expect("png", grey)]))
    cases.append(ok(tiff_chain("self"), "tiff whose IFD links to itself: the loop ends the chain, one page", {"output": {"format": "png"}},
                    input="tiff", images=[expect("png", grey)]))
    cases.append(ok(tiff_chain(1 << 20), "tiff whose second IFD lies past the end: the first page only", {"output": {"format": "png"}},
                    input="tiff", images=[expect("png", grey)]))
    cases.append(bad(tiff_chain(0, first=1 << 20), "tiff whose first IFD lies past the end", "corrupt", {"output": {"format": "png"}}, images=[]))
    cases += svg_cases()
    cases.append(bad("@@@@", "not base64", "corrupt", {"output": {"format": "png"}}, images=[]))
    pw = photo(96, 64, seed=3)
    ref = psnr(decode(save(pw, "WEBP", quality=80)).convert("RGB"), pw)
    cases.append(ok(save(pw, "PNG"), "png to webp at quality 80: at least libwebp 1.6.0's fidelity at quality 80, less 1 dB",
                    {"output": {"format": "webp", "quality": 80}}, input="png", images=[expect("webp", pw, min_psnr=float(np.floor((ref - 1) * 10) / 10))]))
    write("convert", "convert",
          "Inputs made by tests/sources/pillow/make.py with Pillow 12.1.1 and pillow-heif 1.8.1; expected images are Pillow's decoding (or the source pixels), "
          "compared exactly (max_diff 0) for lossless steps and by PSNR in dB (min_psnr) where a lossy codec or another decoder is involved.", cases)


def transform_cases():
    rgb, rgba = pattern(48, 32), pattern(40, 30, alpha=True, seed=1)
    src = save(rgb, "PNG")
    cases = []
    for f in ["lanczos3", "catmull-rom", "linear"]:
        cases.append(ok(src, f"shrink to 20×13 with {f}: Pillow's resize with the same kernel", {"resize": {"width": 20, "height": 13, "fit": "fill", "filter": f}, "output": {"format": "png"}},
                        input="png", image=expect("png", resize(rgb, 20, 13, f))))
    # Pillow steps the sample position by adding the scale, so where (x + 0.5) * scale is a whole number it may land
    # one pixel early; 45×27 to 20×12 never gives a whole number.
    odd = pattern(45, 27)
    cases.append(ok(save(odd, "PNG"), "shrink 45×27 to 20×12 with nearest: the pixel under each centre", {"resize": {"width": 20, "height": 12, "fit": "fill", "filter": "nearest"}, "output": {"format": "png"}},
                    input="png", image=expect("png", resize(odd, 20, 12, "nearest"))))
    cases.append(ok(src, "enlarge to 70×45 with lanczos3", {"resize": {"width": 70, "height": 45, "fit": "fill", "enlarge": True}, "output": {"format": "png"}},
                    input="png", image=expect("png", resize(rgb, 70, 45))))
    cases.append(ok(src, "contain in 24×24: 24×16", {"resize": {"width": 24, "height": 24}, "output": {"format": "png"}},
                    input="png", image=expect("png", resize(rgb, 24, 16))))
    cases.append(ok(src, "width only: 30×20", {"resize": {"width": 30}, "output": {"format": "png"}},
                    input="png", image=expect("png", resize(rgb, 30, 20))))
    cov = resize(rgb, 24, 16)
    cases.append(ok(src, "cover 16×16, centre: a thumbnail", {"resize": {"width": 16, "height": 16, "fit": "cover"}, "output": {"format": "png"}},
                    input="png", image=expect("png", cov.crop((4, 0, 20, 16)))))
    cases.append(ok(src, "cover 16×16, left", {"resize": {"width": 16, "height": 16, "fit": "cover", "position": "left"}, "output": {"format": "png"}},
                    input="png", image=expect("png", cov.crop((0, 0, 16, 16)))))
    cases.append(ok(src, "contain in 100×100 without enlarge: unchanged", {"resize": {"width": 100, "height": 100}, "output": {"format": "png"}},
                    input="png", image=expect("png", rgb)))
    cases.append(ok(save(rgba, "PNG"), "translucent image shrunk to 20×15: Pillow resizes premultiplied (RGBa)", {"resize": {"width": 20, "height": 15, "fit": "fill"}, "output": {"format": "png"}},
                    input="png", image=expect("png", resize(rgba, 20, 15), max_diff=2)))
    cases.append(ok(src, "crop 10,5 20×12", {"crop": {"left": 10, "top": 5, "width": 20, "height": 12}, "output": {"format": "png"}},
                    input="png", image=expect("png", rgb.crop((10, 5, 30, 17)))))
    cases.append(bad(src, "crop outside the image", "crop", {"crop": {"left": 40, "top": 0, "width": 20, "height": 10}}, input="png"))
    for o in range(1, 9):
        b = save(rgb, "PNG", exif=exif_bytes(orientation=o, extra=False))
        cases.append(ok(b, f"png with EXIF orientation {o}: Pillow's exif_transpose", {"output": {"format": "png"}},
                        input="png", image=expect("png", ImageOps.exif_transpose(decode(b)))))
    b6 = save(rgb, "PNG", exif=exif_bytes(orientation=6, extra=False))
    cases.append(ok(b6, "orientation 6, then crop and resize in the oriented frame", {"crop": {"left": 0, "top": 0, "width": 32, "height": 24}, "resize": {"width": 16}, "output": {"format": "png"}},
                    input="png", image=expect("png", resize(ImageOps.exif_transpose(decode(b6)).crop((0, 0, 32, 24)), 16, 12))))
    t = np.asarray(pattern(40, 30, alpha=True, seed=5)).copy()
    t[..., 3] = 128 + t[..., 3] // 2
    t[0, 0, :3] = [200, 100, 50]
    tw = Image.fromarray(t, "RGBA")
    from PIL import PngImagePlugin
    info = PngImagePlugin.PngInfo()
    info.add_itxt("XML:com.adobe.xmp", XMP.decode())
    cases.append(ok(save(tw, "PNG", pnginfo=info, icc_profile=SRGB), "translucent png with an ICC profile and XMP to tiff, keeping metadata: exact, both carried",
                    {"output": {"format": "tiff", "keep_metadata": True}}, input="png", image=expect("tiff", tw),
                    metadata={"icc": "sRGB built-in", "xmp": XMP.decode()}))
    jsrc = photo(40, 30, seed=5)
    jm = save(jsrc, "PNG", pnginfo=info, icc_profile=SRGB)
    cases.append(ok(jm, "png with an ICC profile and XMP to jpeg, keeping metadata: both carried", {"output": {"format": "jpeg", "quality": 95, "keep_metadata": True}},
                    input="png", image=expect("jpeg", jsrc, min_psnr=30), metadata={"icc": "sRGB built-in", "xmp": XMP.decode()}))
    rsrc = photo(32, 24, seed=4)
    rprev = save(rsrc, "JPEG", quality=92, icc_profile=SRGB)
    cases.append(ok(dng(rprev, 32, 24), "a DNG whose preview carries an ICC profile: the profile goes with the image", {"output": {"format": "png"}},
                    input="raw", image=like_reference("png", rprev, rsrc), metadata={"icc": "sRGB built-in"}))
    j = save(photo(48, 32), "JPEG", quality=95)
    cases.append(ok(j, "jpeg resized stays jpeg", {"resize": {"width": 24}, "output": {"quality": 95}},
                    input="jpeg", image=expect("jpeg", resize(decode(j), 24, 16), min_psnr=30)))
    write("transform", "transform", "Expected images are Pillow 12.1.1's resize, crop and exif_transpose of the source pixels.", cases)


def compress_cases():
    big = pattern(160, 120)
    src = save(big, "PNG")
    cases = [
        ok(src, "to at most 6000 bytes of jpeg", {"max_bytes": 6000}, input="png", quality={"min": 30, "max": 90},
           image=dict(expect("jpeg", big, min_psnr=25), max_bytes=6000)),
        ok(src, "to at most 3000 bytes of webp", {"max_bytes": 3000, "format": "webp"}, input="png", quality={"min": 30, "max": 90},
           image=dict(expect("webp", big, min_psnr=25), max_bytes=3000)),
        bad(src, "200 bytes cannot be reached without downscaling", "target", {"max_bytes": 200, "downscale": False}, input="png"),
        ok(src, "1200 bytes: downscaled by steps of 1/√2 until it fits", {"max_bytes": 1200, "min_side": 16}, input="png", quality={"min": 30, "max": 90},
           image={"format": "jpeg", "max_bytes": 1200, "smaller_than": [160, 120]}),
        bad(src, "60 bytes: not even at min_side", "target", {"max_bytes": 60, "min_side": 100}, input="png"),
    ]
    write("compress", "compress", "The sizes and qualities are bounds, not values: a result must fit max_bytes with a quality in range and stay close to the source.", cases)


def stitch_cases():
    a, b, c = pattern(40, 20, seed=1), pattern(20, 20, seed=2), pattern(30, 10, seed=3)
    pa, pb, pc = save(a, "PNG"), save(b, "PNG"), save(c, "PNG")
    cases = []
    v = Image.new("RGB", (40, 20 + 40), "white")
    v.paste(a, (0, 0))
    v.paste(resize(b, 40, 40), (0, 20))
    cases.append({"value": [b64(pa), b64(pb)], "note": "vertical, matched to the first width (Pillow's lanczos)", "params": {"output": {"format": "png"}},
                  "valid": True, "problems": [], "image": expect("png", v)})
    hz = Image.new("RGB", (40 + 20 + 60 + 2 * 3 + 2 * 2, 20 + 2 * 2), "#336699")
    hz.paste(a, (2, 2))
    hz.paste(b, (2 + 40 + 3, 2))
    hz.paste(resize(c, 60, 20), (2 + 40 + 3 + 20 + 3, 2))
    cases.append({"value": [b64(pa), b64(pb), b64(pc)], "note": "horizontal with gap 3, margin 2 and a background",
                  "params": {"direction": "horizontal", "gap": 3, "margin": 2, "background": "#336699", "output": {"format": "png"}},
                  "valid": True, "problems": [], "image": expect("png", hz)})
    g = Image.new("RGB", (40 * 2, 20 * 2), "white")
    g.paste(a, (0, 0))
    g.paste(resize(b, 40, 20), (40, 0))
    g.paste(resize(c, 40, 20), (0, 20))
    cases.append({"value": [b64(pa), b64(pb), b64(pc)], "note": "grid of 2 columns, cells the size of the first", "params": {"direction": "grid", "output": {"format": "png"}},
                  "valid": True, "problems": [], "image": expect("png", g)})
    e = Image.new("RGB", (40, 20 + 20 + 10), "white")
    e.paste(a, (0, 0))
    e.paste(b, (20, 20))
    e.paste(c, (10, 40))
    cases.append({"value": [b64(pa), b64(pb), b64(pc)], "note": "vertical, sizes kept, aligned to the end", "params": {"match": False, "align": "end", "output": {"format": "png"}},
                  "valid": True, "problems": [], "image": expect("png", e)})
    cases.append({"value": [b64(pa), b64(b"not an image")], "note": "the second image cannot be used", "params": {}, "valid": False, "problems": ["format"], "at": 2})
    write("stitch", "stitch", "Expected images are composed with Pillow 12.1.1 from the source pixels.", cases)


def exif_list(entries):
    return [{"ifd": i, "tag": t, "name": n, "type": ty, "value": v} for i, t, n, ty, v in entries]


EXIF_FULL = [
    ("ifd0", 0x010F, "Make", "ascii", "GearCam"),
    ("ifd0", 0x0110, "Model", "ascii", "Model 1"),
    ("ifd0", 0x0112, "Orientation", "short", "6"),
    ("ifd0", 0x0131, "Software", "ascii", "make_cases.py"),
    ("exif", 0x829A, "ExposureTime", "rational", "1/125"),
    ("exif", 0x8827, "PhotographicSensitivity", "short", "200"),
    ("exif", 0x9003, "DateTimeOriginal", "ascii", "2026:12:05 10:20:30"),
    ("gps", 1, "GPSLatitudeRef", "ascii", "N"),
    ("gps", 2, "GPSLatitude", "rational", "31/1 13/1 30/1"),
    ("gps", 3, "GPSLongitudeRef", "ascii", "E"),
    ("gps", 4, "GPSLongitude", "rational", "121/1 28/1 12/1"),
    ("gps", 5, "GPSAltitudeRef", "byte", "00"),
    ("gps", 6, "GPSAltitude", "rational", "25/2"),
]
GPS = {"latitude": 31 + 13 / 60 + 30 / 3600, "longitude": 121 + 28 / 60 + 12 / 3600, "altitude": 12.5}


def sorted_exif(entries):
    order = {"ifd0": 0, "exif": 1, "gps": 2, "interop": 3, "ifd1": 4}
    return sorted(entries, key=lambda e: (order[e[0]], e[1]))


def metadata_cases():
    rgb = pattern(24, 16)
    icc_info = {"description": "sRGB built-in", "color_space": "RGB", "device_class": "mntr", "version": icc_version(SRGB), "bytes": len(SRGB)}
    exif = exif_bytes(orientation=6, gps=True)
    full = sorted_exif(EXIF_FULL)
    cases = []
    j = save(rgb, "JPEG", quality=90, exif=exif, xmp=XMP, icc_profile=SRGB)
    cases.append(ok(j, "jpeg with EXIF (GPS), XMP and an ICC profile, written by Pillow", input="jpeg", width=24, height=16, pages=1, orientation=6,
                    exif=exif_list(full), gps=GPS, xmp=XMP.decode(), icc=icc_info))
    p = save(rgb, "PNG", exif=exif, icc_profile=SRGB)
    cases.append(ok(p, "png with eXIf and iCCP", input="png", width=24, height=16, pages=1, orientation=6, exif=exif_list(full), gps=GPS, icc=icc_info))
    w = save(rgb, "WEBP", lossless=True, exif=exif, xmp=XMP, icc_profile=SRGB)
    cases.append(ok(w, "webp with EXIF, XMP and ICCP chunks", input="webp", width=24, height=16, pages=1, orientation=6,
                    exif=exif_list(full), gps=GPS, xmp=XMP.decode(), icc=icc_info))
    h = save(rgb, "HEIF", quality=90, exif=exif, xmp=XMP)
    cases.append(ok(h, "heic with Exif and XMP items: the EXIF orientation is not applied (ISO/IEC 23008-12 6.5.10)", input="heic", width=24, height=16, pages=1, orientation=1,
                    exif=exif_list(full), gps=GPS, xmp=XMP.decode()))
    cases.append(ok(save(rgb, "PNG"), "png without metadata", input="png", width=24, height=16, pages=1, orientation=1, exif=None))
    cases.append(bad(b"GIF89a....", "gif is not read", "format"))
    for c in cases:
        if c.get("exif") is None:
            c.pop("exif", None)
    write("readMetadata", "readMetadata", "Inputs carry metadata written by Pillow 12.1.1 and pillow-heif 1.8.1 from the values in make_cases.py (EXIF_FULL, XMP, Pillow's built-in sRGB profile); the expected tags are those values.", cases)


def write_cases():
    rgb = pattern(24, 16)
    cases = []
    j = save(rgb, "JPEG", quality=90, exif=exif_bytes())
    after = sorted_exif([e for e in EXIF_FULL if e[0] in ("ifd0", "exif") and e[2] not in ("Make", "Orientation")] + [("ifd0", 0x013B, "Artist", "ascii", "Ada")])
    cases.append(ok(j, "set Artist, remove Make, set the XMP packet: the scans are unchanged", {"exif": [{"tag": "Artist", "value": "Ada"}, {"tag": "Make", "value": None}], "xmp": XMP.decode()},
                    input="jpeg", image=scans_only(expect("jpeg", decode(j))), metadata={"exif": exif_list(after), "xmp": XMP.decode()}))
    p = save(rgb, "PNG")
    cases.append(ok(p, "png without EXIF: an eXIf chunk is added", {"exif": [{"tag": "Artist", "value": "Ada"}, {"tag": "DateTimeOriginal", "ifd": "exif", "value": "2026:12:05 08:00:00"}]},
                    input="png", image=expect("png", rgb), metadata={"exif": exif_list([("ifd0", 0x013B, "Artist", "ascii", "Ada"), ("exif", 0x9003, "DateTimeOriginal", "ascii", "2026:12:05 08:00:00")])}))
    w = save(rgb, "WEBP", lossless=True, xmp=XMP)
    cases.append(ok(w, "webp: remove the XMP packet", {"xmp": ""}, input="webp", image=expect("webp", rgb), metadata={"xmp": None}))
    big = XMP.decode().replace("</x:xmpmeta>", "</x:xmpmeta>" + " " * 70000)
    cases.append(bad(j, "an XMP packet over the 64 KiB of one APP1 segment (extended XMP is not written)", "metadata", {"xmp": big}, input="jpeg"))
    cases.append(bad(save(rgb, "BMP"), "bmp holds no metadata", "metadata", {"xmp": XMP.decode()}, input="bmp"))
    write("writeMetadata", "writeMetadata", "metadata is what readMetadata gives for the written file; exif lists every tag, xmp null means none.", cases)


def strip_cases():
    rgb = pattern(24, 16)
    cases = []
    exif = exif_bytes(orientation=6, gps=True)
    j = save(rgb, "JPEG", quality=90, exif=exif, xmp=XMP, icc_profile=SRGB, comment=b"a comment")
    cases.append(ok(j, "jpeg: everything goes but the ICC profile and the orientation", input="jpeg",
                    image=scans_only(expect("jpeg", decode(j))), removed=["exif", "gps", "xmp", "comment"],
                    metadata={"exif": exif_list([("ifd0", 0x0112, "Orientation", "short", "6")]), "icc": True}))
    cases.append(ok(j, "jpeg with keep_icc and keep_orientation false: nothing but the pixels", {"keep_icc": False, "keep_orientation": False}, input="jpeg",
                    image=scans_only(expect("jpeg", decode(j))), removed=["exif", "gps", "xmp", "icc", "comment"], metadata={"exif": [], "icc": False}))
    pi = Image.new("RGB", (24, 16))
    pi.paste(rgb)
    from PIL import PngImagePlugin
    info = PngImagePlugin.PngInfo()
    info.add_text("Comment", "hello")
    info.add_itxt("XML:com.adobe.xmp", XMP.decode())
    p = save(pi, "PNG", pnginfo=info, exif=exif_bytes(gps=True))
    cases.append(ok(p, "png with text, XMP and eXIf (GPS)", input="png", image=expect("png", rgb), removed=["exif", "gps", "xmp", "text"],
                    metadata={"exif": [], "icc": False}))
    w = save(rgb, "WEBP", lossless=True, exif=exif_bytes(gps=True), xmp=XMP, icc_profile=SRGB)
    cases.append(ok(w, "webp with EXIF, XMP and ICCP", input="webp", image=expect("webp", rgb), removed=["exif", "gps", "xmp"],
                    metadata={"exif": [], "icc": True}))
    h = save(photo(24, 16), "HEIF", quality=90, exif=exif_bytes(gps=True))
    cases.append(ok(h, "heic is decoded and written again", input="heic", image=expect("heic", decode(h), min_psnr=30), removed=["exif", "gps"],
                    metadata={"exif": [], "icc": False}))
    t = save(rgb, "TIFF", exif=exif_bytes(gps=True))
    cases.append(ok(t, "tiff is decoded and written again", input="tiff", image=expect("tiff", rgb), removed=["exif", "gps"], metadata={"icc": False}))
    write("stripMetadata", "stripMetadata", "metadata is what readMetadata gives for the stripped file (exif null: the file is a TIFF whose own layout tags remain); icc says whether a profile is left.", cases)


def srgb_to_linear(c):
    c = c / 255.0
    return np.where(c <= 0.04045, c / 12.92, ((c + 0.055) / 1.055) ** 2.4)


def linear_to_srgb(c):
    c = np.clip(c, 0, 1)
    return np.round(255 * np.where(c <= 0.0031308, 12.92 * c, 1.055 * c ** (1 / 2.4) - 0.055)).astype(np.uint8)


def rgb_matrix(prim, white=(0.3127, 0.3290)):
    def xyz(x, y):
        return np.array([x / y, 1.0, (1 - x - y) / y])
    m = np.stack([xyz(*p) for p in prim], axis=1)
    s = np.linalg.solve(m, xyz(*white))
    return m * s


SRGB_M = rgb_matrix([(0.64, 0.33), (0.30, 0.60), (0.15, 0.06)])
P3_M = rgb_matrix([(0.680, 0.320), (0.265, 0.690), (0.150, 0.060)])
ADOBE_M = rgb_matrix([(0.64, 0.33), (0.21, 0.71), (0.15, 0.06)])


def raised_black_profile(t0):
    """Pillow's sRGB profile with its three TRC tags replaced by one 'curv' of 1024 entries, t0 + (1 - t0)·x^2.2, and its
    description by "Raised black" (ICC.1:2022 sections 7.3 tag table, 10.6 curveType, 10.15 multiLocalizedUnicodeType)."""
    n = struct.unpack(">I", SRGB[128:132])[0]
    tags = [struct.unpack(">4sII", SRGB[132 + 12 * i : 144 + 12 * i]) for i in range(n)]
    x = np.linspace(0, 1, 1024)
    curv = b"curv" + bytes(4) + struct.pack(">I", 1024) + struct.pack(">1024H", *np.round(65535 * (t0 + (1 - t0) * x**2.2)).astype(int))
    name = "Raised black".encode("utf-16-be")
    desc = b"mluc" + bytes(4) + struct.pack(">II2s2sII", 1, 12, b"en", b"US", len(name), 28) + name
    data = {}
    for sig, off, size in tags:
        data[sig] = {b"rTRC": curv, b"gTRC": curv, b"bTRC": curv, b"desc": desc}.get(sig, SRGB[off : off + size])
    body, table, at = b"", b"", 128 + 4 + 12 * n
    for sig, _, _ in tags:
        d = data[sig] + bytes(-len(data[sig]) % 4)
        table += struct.pack(">4sII", sig, at + len(body), len(data[sig]))
        body += d
    out = bytearray(SRGB[:128] + struct.pack(">I", n) + table + body)
    out[0:4] = struct.pack(">I", len(out))
    return bytes(out)


def color_cases():
    rgb = pattern(24, 16)
    lin = srgb_to_linear(np.asarray(rgb, np.float64))
    xyz = lin @ SRGB_M.T
    p3 = Image.fromarray(linear_to_srgb(xyz @ np.linalg.inv(P3_M).T), "RGB")
    adobe_lin = np.clip(xyz @ np.linalg.inv(ADOBE_M).T, 0, 1)
    adobe = Image.fromarray(np.round(255 * adobe_lin ** (256 / 563)).astype(np.uint8), "RGB")
    gray = Image.fromarray(linear_to_srgb(xyz[..., 1]), "L").convert("RGB")
    src = save(rgb, "PNG")
    cases = [
        ok(src, "sRGB to Display P3: the matrices of IEC 61966-2-1 and SMPTE EG 432-1 with the sRGB curve (numpy)", {"to": "display-p3", "output": {"format": "png"}},
           input="png", image=expect("png", p3, max_diff=2), metadata={"icc": "Display P3"}),
        ok(src, "sRGB to Adobe RGB (1998)", {"to": "adobe-rgb", "output": {"format": "png"}}, input="png", image=expect("png", adobe, max_diff=2),
           metadata={"icc": "Adobe RGB (1998) compatible"}),
        ok(src, "sRGB to gray: the luminance Y with the sRGB curve", {"to": "gray", "output": {"format": "png"}}, input="png", image=expect("png", gray, max_diff=3),
           metadata={"icc": "Gray D50 sRGB curve"}),
        ok(src, "sRGB to srgb without embedding: unchanged, no profile", {"to": "srgb", "output": {"format": "png"}}, input="png", image=expect("png", rgb, max_diff=1),
           metadata={"icc": None}),
        ok(src, "to the profile given (Pillow's sRGB): unchanged, that profile embedded", {"to": "profile", "profile": b64(SRGB), "output": {"format": "png"}},
           input="png", image=expect("png", rgb, max_diff=1), metadata={"icc": "sRGB built-in"}),
    ]
    p3src = save(p3, "PNG", icc_profile=None)
    cmyk = Image.fromarray(np.stack([np.asarray(rgb)[..., 0], np.asarray(rgb)[..., 1], np.asarray(rgb)[..., 2], np.full((16, 24), 40, np.uint8)], axis=-1), "CMYK")
    cj = save(cmyk, "JPEG", quality=95)
    cd = np.asarray(decode(cj), np.float64)
    naive = Image.fromarray(np.round(255 * (1 - cd[..., :3] / 255) * (1 - cd[..., 3:] / 255)).astype(np.uint8), "RGB")
    cases.append(ok(cj, "CMYK jpeg without a profile: plain ink amounts, then sRGB", {"to": "srgb", "output": {"format": "png"}}, input="jpeg",
                    image=expect("png", naive, max_diff=2), metadata={"icc": None}))
    del p3src
    # A destination whose black is not zero: sRGB's colorants with the curve t0 + (1 - t0)·x^2.2 on every channel.
    # Relative colorimetric with black point compensation (the contract's intent) scales XYZ by (1 - t0) and adds
    # t0·white (Little CMS 2.20 src/cmscnvrt.c, ComputeBlackPointCompensation), which this curve undoes: the result is the
    # linear sRGB value to the power 1/2.2. Without the compensation shadows under t0 are clipped to 0.
    t0 = 0.05
    raised = raised_black_profile(t0)
    bpc = Image.fromarray(np.round(255 * np.clip(srgb_to_linear(np.asarray(rgb, np.float64)), 0, 1) ** (1 / 2.2)).astype(np.uint8), "RGB")
    cases.append(ok(src, "to a given profile whose black is not zero: black point compensation", {"to": "profile", "profile": b64(raised), "output": {"format": "png"}},
                    input="png", image=expect("png", bpc, max_diff=3), metadata={"icc": "Raised black"}))
    write("convertColor", "convertColor", "Expected colours are computed with numpy from the standards' primaries and curves, not by Little CMS.", cases)


def watermark_cases():
    base = pattern(64, 48)
    mark = pattern(16, 8, alpha=False, seed=5)
    src = save(base, "PNG")
    w = round(0.25 * 64)
    m = resize(mark, w, round(w * 8 / 16))
    exp = np.asarray(base, np.float64).copy()
    x0, y0 = 64 - m.width - round(0.02 * 64), 48 - m.height - round(0.02 * 64)
    k = round(0.5 * 256) / 256
    exp[y0 : y0 + m.height, x0 : x0 + m.width] = np.asarray(m, np.float64) * k + exp[y0 : y0 + m.height, x0 : x0 + m.width] * (1 - k)
    expimg = Image.fromarray(np.round(exp).astype(np.uint8), "RGB")
    cases = [
        ok(src, "an image mark at a quarter of the width, bottom right, half opaque", {"mark": b64(save(mark, "PNG")), "output": {"format": "png"}},
           input="png", image=expect("png", expimg, max_diff=2)),
        ok(src, "text at the centre: only the box of the text may change", {"text": {"content": "Gear"}, "position": "center", "size": 0.5, "output": {"format": "png"}},
           input="png", image=dict(expect("png", base), changed=[14, 14, 50, 34])),
        ok(src, "text with an outline, turned 30°, repeated", {"text": {"content": "Gear", "color": "#ff0000", "outline": "#000000"}, "position": "tile", "angle": 30, "output": {"format": "png"}},
           input="png", image=dict(expect("png", base), changed=[0, 0, 64, 48])),
    ]
    write("watermark", "watermark", "The image mark is compared with numpy's blend of Pillow's resized mark; text is checked by where the pixels change (changed: left, top, right, bottom of the only area that may differ, and must differ somewhere).", cases)


convert_cases()
transform_cases()
compress_cases()
stitch_cases()
metadata_cases()
write_cases()
strip_cases()
color_cases()
watermark_cases()
print("ok", file=sys.stderr)
