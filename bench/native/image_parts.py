# Native benchmark of Pillow 13.0.0 (HEIC through pillow-heif 1.9.0) and pyvips 3.2.0 (libvips 8.18.8 from
# pyvips-binary) on the cases of one part,
# for devkit v0.12.2 gearbench (bench/native.yaml): image_parts.py CANDIDATE PART prints "value <ns> <cpu-ns> <B>"
# per sample, "mem <bytes>" when GEARBENCH_MEM=1, and "cases <passed>/<total>". Allocations come from tracemalloc,
# which sees what Python allocates, not the pixel buffers of the C libraries. The large inputs are the files
# bench/geninputs writes, the same the Go candidates get.
import base64
import functools
import gc
import io
import json
import math
import os
import subprocess
import sys
import signal
import tempfile
import time
import tracemalloc

import numpy as np
from PIL import Image, ImageCms, ImageOps

CANDIDATE, PART = sys.argv[1], sys.argv[2]
# Everything this process writes goes under WORK: Python 3.14's tempfile.TemporaryDirectory removes it when the
# object is finalized at interpreter exit, also after an exception; SIGTERM is turned into SystemExit to get there.
WORK = tempfile.TemporaryDirectory(prefix="image-parts-")
GENERATED = None
signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))


def workdir():
    return tempfile.mkdtemp(dir=WORK.name)

mem = os.environ.get("GEARBENCH_MEM") == "1"
if mem:
    tracemalloc.start()
    before = tracemalloc.get_traced_memory()[0]

if CANDIDATE == "pyvips":
    import pyvips
if CANDIDATE == "cairosvg":
    import cairosvg.parser
    import cairosvg.surface
try:
    import pillow_heif

    pillow_heif.register_heif_opener()
except ImportError:
    pillow_heif = None


def cases_of(file):
    with open(os.path.join("..", "tests", "cases", file), encoding="utf-8") as f:
        return json.load(f)["cases"]


def want(c):
    return c["image"] if "image" in c else c["images"][0]


def generated():
    d = workdir()
    subprocess.run(["go", "run", "./geninputs", d], check=True)
    out = {}
    for name in os.listdir(d):
        with open(os.path.join(d, name), "rb") as f:
            out[name] = f.read()
    return out


def large(data, ref):
    return {"bytes": data, "image": {"ref": base64.b64encode(ref).decode(), "min_psnr": 30.0}}


def data(c):
    return c["bytes"] if "bytes" in c else base64.b64decode(c["value"])


def go_round(x):
    return int(math.floor(x + 0.5))


def fit(sw, sh, r):
    bw, bh = int(r.get("width", 0)), int(r.get("height", 0))
    if bw == 0:
        bw = max(1, go_round(sw * bh / sh))
    if bh == 0:
        bh = max(1, go_round(sh * bw / sw))
    enlarge = r.get("enlarge", False)
    if r.get("fit", "contain") == "fill":
        return (bw, bh) if enlarge else (min(bw, sw), min(bh, sh))
    s = min(bw / sw, bh / sh)
    if not enlarge:
        s = min(s, 1)
    return max(1, go_round(sw * s)), max(1, go_round(sh * s))


def select():
    global GENERATED
    g = GENERATED = GENERATED or generated()
    if PART == "JPEG 解码":
        cs = [c for c in cases_of("convert.json") if c["note"].startswith("jpeg to png")]
        return cs + [large(g["photo.jpg"], g["source.png"])]
    if PART == "WebP 解码":
        cs = [c for c in cases_of("convert.json") if c["note"].startswith(("lossy webp", "lossless webp to png"))]
        return cs + [large(g["photo.webp"], g["source.png"])]
    if PART == "缩放":
        cs = []
        for c in cases_of("transform.json"):
            p = c.get("params", {})
            r = p.get("resize")
            if r and "crop" not in p and r.get("fit") != "cover" and c.get("input") == "png":
                cs.append(c)
        big = {"bytes": g["big.png"], "params": {"resize": {"width": 600, "height": 400, "fit": "fill"}},
               "image": {"ref": base64.b64encode(g["small.png"]).decode(), "min_psnr": 30.0}}
        if CANDIDATE != "pyvips":
            big["decoded"] = Image.open(io.BytesIO(big["bytes"])).convert("RGBA")
        else:
            big["decoded"] = pyvips.Image.new_from_buffer(big["bytes"], "").copy_memory()
        return cs + [big]
    if PART in CODECS:
        return codec_cases(g)
    if PART == "裁剪与方向":
        cs = [c for c in cases_of("transform.json") if c.get("valid") and "resize" not in c.get("params", {})]
        big = {"orientation": 6, "params": {"crop": {"left": 100, "top": 50, "width": 1000, "height": 800}},
               "image": {"ref": base64.b64encode(g["oriented.png"]).decode(), "max_diff": 0}}
        big["decoded"] = Image.open(io.BytesIO(g["source.png"])).convert("RGBA") if CANDIDATE != "pyvips" else pyvips.Image.new_from_buffer(g["source.png"], "").copy_memory()
        return cs + [big]
    if PART in PAGED:
        fmt = PAGED[PART]
        ref = {"ref": base64.b64encode(g["source.png"]).decode(), "max_diff": 0}
        cs = [c for c in cases_of("convert.json") if c.get("valid") and (c.get("input") == fmt or out_format(c) == fmt)]
        cs += [{"bytes": g["source." + fmt], "input": fmt, "image": ref},
               {"bytes": g["source.png"], "input": "png", "params": {"output": {"format": fmt}}, "image": ref}]
        for c in cs:
            if c["input"] != fmt:
                c["source"] = paged_source(c)
        return cs
    if PART == "ICC 转换":
        cs = [c for c in cases_of("convertColor.json") if c.get("valid") and c.get("input") == "png" and c["params"].get("to") in ICC_TARGETS]
        for t in ICC_TARGETS:
            cs.append({"bytes": g["source.png"], "params": {"to": t}, "image": {"ref": base64.b64encode(g[t + ".png"]).decode(), "max_diff": 4 if t == "gray" else 2}})
        for c in cs:
            c["source"] = Image.open(io.BytesIO(data(c))).convert("RGB")
            c["source"].load()
        return cs
    if PART == "SVG 栅格化":
        cs = [c for c in cases_of("convert.json") if c.get("input") == "svg" and c.get("valid")]
        return cs + [{"bytes": g["rects.svg"], "image": {"ref": base64.b64encode(g["rects.png"]).decode(), "width": 1200, "height": 800, "max_diff": 0}}]
    if PART == "文字与图片水印":
        cs = [c for c in cases_of("watermark.json") if c.get("valid")]
        cs += [c | {"bytes": g["source.png"]} for c in json.loads(g["watermark.json"])]
        for c in cs:
            if CANDIDATE == "pyvips":
                c["decoded"] = pyvips.Image.new_from_buffer(data(c), "").copy_memory()
            else:
                c["decoded"] = Image.open(io.BytesIO(data(c))).convert("RGBA")
            m = c["params"].get("mark")
            if m and CANDIDATE == "pyvips":
                v = pyvips.Image.new_from_buffer(base64.b64decode(m), "")
                c["mark"] = (v if v.hasalpha() else v.bandjoin_const(255)).copy_memory()
            elif m:
                c["mark"] = Image.open(io.BytesIO(base64.b64decode(m))).convert("RGBA")
        return cs
    if PART == "EXIF 读写":
        tags = json.loads(g["exif.json"])
        cs = [c for c in cases_of("readMetadata.json") if c.get("valid") and "exif" in c]
        return cs + [{"bytes": g["photo-exif.jpg"], "input": "jpeg", "exif": tags["read"]},
                     {"bytes": g["photo-exif.jpg"], "input": "jpeg", "edit": True, "exif": tags["written"]}]
    sys.exit(f"no part {PART}")


CODECS = {
    "JPEG 编码": "jpeg",
    "PNG 编解码": "png",
    "WebP 编码": "webp",
    "AVIF 编解码": "avif",
    "HEIC/HEIF 编解码": "heic",
}
PILLOW_FORMATS = {"jpeg": "JPEG", "png": "PNG", "webp": "WEBP", "avif": "AVIF", "heic": "HEIF"}


PAGED = {"TIFF 编解码": "tiff", "BMP 编解码": "bmp"}
ICC_TARGETS = ["display-p3", "adobe-rgb", "gray"]
PROFILES = {}


def profile(name):
    if name not in PROFILES:
        PROFILES[name] = ImageCms.ImageCmsProfile(io.BytesIO(GENERATED[name + ".icc"]))
    return PROFILES[name]


def out_format(c):
    return c.get("params", {}).get("output", {}).get("format")


def paged_source(c):
    if CANDIDATE == "pyvips":
        return pyvips.Image.new_from_buffer(data(c), "").copy_memory()
    im = Image.open(io.BytesIO(data(c)))
    im.load()
    return im


def paged_run(c):
    fmt = PAGED[PART]
    if c["input"] == fmt:
        pages = c.get("params", {}).get("pages")
        if CANDIDATE == "pyvips":
            n = pyvips.Image.new_from_buffer(data(c), "").get("n-pages") if fmt == "tiff" else 1
            idx = [p - 1 for p in pages] if pages else range(n)
            ims = [pyvips.Image.new_from_buffer(data(c), "", page=i).copy_memory() if fmt == "tiff" else pyvips.Image.new_from_buffer(data(c), "").copy_memory() for i in idx]
        else:
            im = Image.open(io.BytesIO(data(c)))
            idx = [p - 1 for p in pages] if pages else range(getattr(im, "n_frames", 1))
            ims = []
            for i in idx:
                im.seek(i)
                ims.append(im.convert("RGBA"))
    else:
        ims = [c["source"]]
    if out_format(c) != fmt:
        return ims
    if CANDIDATE == "pyvips":
        if fmt == "bmp":
            return ims[0].magicksave_buffer(format="bmp")
        im = pyvips.Image.arrayjoin(ims, across=1) if len(ims) > 1 else ims[0]
        if len(ims) > 1:
            im = im.copy()
            im.set_type(pyvips.GValue.gint_type, "page-height", ims[0].height)
        return im.tiffsave_buffer(compression="deflate", predictor="horizontal")
    b = io.BytesIO()
    if fmt == "bmp":
        first = ims[0]
        if first.mode == "RGBA":
            bg = Image.new("RGBA", first.size, (255, 255, 255, 255))
            first = Image.alpha_composite(bg, first).convert("RGB")
        first.save(b, "BMP")
    else:
        ims[0].save(b, "TIFF", compression="tiff_adobe_deflate", save_all=True, append_images=ims[1:])
    return b.getvalue()


def paged_passed(c):
    try:
        got = run(c)
    except Exception:
        return False
    ws = [c["image"]] if "image" in c else c.get("images", [])
    if isinstance(got, bytes) and got[:4] == b"RAW0":
        got = raw_frames(got)
    if isinstance(got, bytes):
        im = Image.open(io.BytesIO(got))
        if "pages" in ws[0] and getattr(im, "n_frames", 1) != ws[0]["pages"]:
            return False
        got = [np.asarray(im.convert("RGBA"), np.int64)]
        ws = ws[:1]
    else:
        got = [rgba(g) for g in got]
    if len(got) != len(ws):
        return False
    return all(compare(g, w) for g, w in zip(got, ws))


def output_is(fmt, c):
    p = c.get("params", {})
    o = p.get("output", {})
    return o.get("format") == fmt and c.get("input") != fmt and c.get("valid") and "resize" not in p and p.get("pages") is None


def encode_case(g, quality, lossless):
    w = {"ref": base64.b64encode(g["source.png"]).decode()}
    if lossless:
        w["max_diff"] = 0
    else:
        w["min_psnr"] = 30.0
    return {"bytes": g["source.png"], "params": {"output": {"quality": quality, "lossless": lossless}}, "image": w}


def decode_case(g, name):
    c = large(g[name], g["source.png"])
    c["encoded"] = True
    return c


def codec_cases(g):
    fmt = CODECS[PART]
    if PART == "JPEG 编码":
        cs = [c for c in cases_of("convert.json") if output_is(fmt, c)] + [encode_case(g, 85, False)]
    elif PART == "PNG 编解码":
        cs = [c for c in cases_of("transform.json") if c["note"].startswith("png with EXIF orientation 1")]
        exact = decode_case(g, "source.png")
        exact["image"] = {"ref": exact["image"]["ref"], "max_diff": 0}
        cs += [encode_case(g, 0, True), exact]
    elif PART == "WebP 编码":
        cs = [c for c in cases_of("convert.json") if output_is(fmt, c)] + [encode_case(g, 80, False), encode_case(g, 0, True)]
    else:
        cs = [c for c in cases_of("convert.json") if c.get("valid") and (c.get("input") == fmt or output_is(fmt, c))]
        cs += [encode_case(g, 60, False), decode_case(g, "photo." + fmt)]
    for c in cs:
        if not decodes(c):
            c["source"] = source_of(c)
    return cs


def decodes(c):
    return c.get("input") == CODECS[PART] or c.get("encoded")


def background(c):
    h = c.get("params", {}).get("background", "#ffffff").lstrip("#")
    return [int(h[i : i + 2], 16) for i in (0, 2, 4)]


def source_of(c):
    jpeg = CODECS[PART] == "jpeg"
    if CANDIDATE != "pyvips":
        im = Image.open(io.BytesIO(data(c))).convert("RGBA")
        if im.getextrema()[3][0] == 255:
            im = im.convert("RGB")
        elif jpeg:
            bg = Image.new("RGBA", im.size, tuple(background(c)) + (255,))
            im = Image.alpha_composite(bg, im).convert("RGB")
        im.load()
        return im
    im = pyvips.Image.new_from_buffer(data(c), "")
    if jpeg and im.hasalpha():
        im = im.flatten(background=background(c))
    return im.copy_memory()


def codec_run(c):
    fmt = CODECS[PART]
    if decodes(c):
        if CANDIDATE == "pillow":
            return Image.open(io.BytesIO(data(c))).convert("RGBA")
        return pyvips.Image.new_from_buffer(data(c), "", access="sequential").copy_memory()
    o = c["params"]["output"]
    q, lossless = int(o.get("quality", 0)), bool(o.get("lossless", False))
    im = c["source"]
    if CANDIDATE == "pillow":
        b = io.BytesIO()
        opts = {}
        if fmt in ("jpeg", "webp", "avif", "heic") and q:
            opts["quality"] = q
        if fmt in ("webp", "heic") and lossless:
            opts["lossless"] = True
        if fmt == "avif" and lossless:
            opts["quality"] = 100
        im.save(b, PILLOW_FORMATS[fmt], **opts)
        return b.getvalue()
    if fmt == "jpeg":
        return im.jpegsave_buffer(Q=q)
    if fmt == "png":
        return im.pngsave_buffer(compression=6, filter="all")
    if fmt == "webp":
        return im.webpsave_buffer(Q=q or 75, lossless=lossless)
    return im.heifsave_buffer(Q=q or 50, lossless=lossless, compression="av1" if fmt == "avif" else "hevc")


def mark_params(c):
    p = c["params"]
    t = p.get("text") or {}
    return {"size": p.get("size", 0.25), "opacity": p.get("opacity", 0.5), "position": p.get("position", "bottom-right"),
            "margin": p.get("margin", 0.02), "spacing": p.get("spacing", 1), "angle": p.get("angle", 0),
            "content": t.get("content"), "color": t.get("color", "#ffffff"), "outline": t.get("outline")}


def hex_color(s):
    s = s.lstrip("#")
    return tuple(int(s[i : i + 2], 16) for i in (0, 2, 4))


def mark_places(W, H, sw, sh, p):
    """The Gear's placement (ops.ApplyWatermark): the stamp's top-left corners."""
    margin = go_round(p["margin"] * W)
    if p["position"] == "tile":
        sx, sy = max(1, go_round(sw * (1 + p["spacing"]))), max(1, go_round(sh * (1 + p["spacing"])))
        return [(x, y) for y in range(margin, H, sy) for x in range(margin, W, sx)]
    pos = p["position"]
    x, y = (W - sw) // 2, (H - sh) // 2
    if pos in ("left", "top-left", "bottom-left"):
        x = margin
    if pos in ("right", "top-right", "bottom-right"):
        x = W - sw - margin
    if pos in ("top", "top-left", "top-right"):
        y = margin
    if pos in ("bottom", "bottom-left", "bottom-right"):
        y = H - sh - margin
    return [(x, y)]


FONTS = {}


def pillow_font(size):
    if size not in FONTS:
        from PIL import ImageFont

        FONTS[size] = ImageFont.truetype(go_regular(), size)
    return FONTS[size]


def pillow_watermark(c):
    from PIL import ImageDraw

    p = mark_params(c)
    base = c["decoded"].copy()
    width = p["size"] * base.width
    if "mark" in c:
        m = c["mark"]
        stamp = m.resize((max(1, go_round(width)), max(1, go_round(width * m.height / m.width))), Image.LANCZOS)
    else:
        size = 100 * width / pillow_font(100).getlength(p["content"])
        font = pillow_font(size)
        ascent, descent = font.getmetrics()
        pad = max(1, go_round(size / 20)) if p["outline"] else 0
        stamp = Image.new("RGBA", (math.ceil(width + 2 * pad), math.ceil(ascent + descent + 2 * pad)))
        ImageDraw.Draw(stamp).text((pad, pad), p["content"], font=font, fill=hex_color(p["color"]),
                                   stroke_width=pad, stroke_fill=hex_color(p["outline"]) if p["outline"] else None)
    if p["angle"]:
        stamp = stamp.rotate(p["angle"], Image.BILINEAR, expand=True)
    a = stamp.getchannel("A").point(lambda v: go_round(v * p["opacity"]))
    stamp.putalpha(a)
    for x, y in mark_places(base.width, base.height, stamp.width, stamp.height, p):
        sx, sy = max(0, -x), max(0, -y)
        part = stamp.crop((sx, sy, min(stamp.width, base.width - x), min(stamp.height, base.height - y)))
        base.alpha_composite(part, (x + sx, y + sy))
    return base


def vips_watermark(c):
    p = mark_params(c)
    base = c["decoded"]
    width = p["size"] * base.width
    if "mark" in c:
        m = c["mark"].premultiply()
        w, h = max(1, go_round(width)), max(1, go_round(width * m.height / m.width))
        stamp = m.resize(w / m.width, vscale=h / m.height, kernel="lanczos3").unpremultiply().cast("uchar")
    else:
        probe = pyvips.Image.text(p["content"], fontfile=go_regular(), font="Go 100", dpi=72)
        dpi = 72 * width / probe.width
        mask = pyvips.Image.text(p["content"], fontfile=go_regular(), font="Go 100", dpi=dpi)
        pad = max(1, go_round(100 * dpi / 72 / 20)) if p["outline"] else 0
        mask = mask.embed(pad, pad, mask.width + 2 * pad, mask.height + 2 * pad)
        stamp = mask.new_from_image(list(hex_color(p["color"]))).bandjoin(mask).copy(interpretation="srgb")
        if pad:
            edge = mask.rank(2 * pad + 1, 2 * pad + 1, (2 * pad + 1) ** 2 - 1)
            stamp = edge.new_from_image(list(hex_color(p["outline"]))).bandjoin(edge).copy(interpretation="srgb").composite2(stamp, "over")
    if p["angle"]:
        stamp = stamp.premultiply().rotate(-p["angle"], interpolate=pyvips.Interpolate.new("bilinear")).unpremultiply()
    stamp = (stamp * [1, 1, 1, p["opacity"]]).cast("uchar")
    places = mark_places(base.width, base.height, stamp.width, stamp.height, p)
    return base.composite([stamp] * len(places), "over", x=[x for x, _ in places], y=[y for _, y in places]).cast("uchar").copy_memory()


PILLOW_FILTERS = {"lanczos3": Image.LANCZOS, "catmull-rom": Image.BICUBIC, "linear": Image.BILINEAR, "nearest": Image.NEAREST}
VIPS_KERNELS = {"lanczos3": "lanczos3", "catmull-rom": "cubic", "linear": "linear", "nearest": "nearest"}


def pillow_run(c):
    if PART == "文字与图片水印":
        return pillow_watermark(c)
    if PART in PAGED:
        return paged_run(c)
    if PART == "ICC 转换":
        t = c["params"]["to"]
        return ImageCms.profileToProfile(c["source"], profile("srgb"), profile(t), renderingIntent=1, outputMode="L" if t == "gray" else "RGB",
                                         flags=ImageCms.Flags.BLACKPOINTCOMPENSATION)
    if PART == "裁剪与方向":
        im = c["decoded"].transpose(Image.Transpose.ROTATE_270) if "decoded" in c else ImageOps.exif_transpose(Image.open(io.BytesIO(data(c))))
        r = c.get("params", {}).get("crop")
        if r:
            im = im.crop((r["left"], r["top"], r["left"] + r["width"], r["top"] + r["height"]))
        return im
    if PART in CODECS:
        return codec_run(c)
    if PART == "缩放":
        im = c.get("decoded") or Image.open(io.BytesIO(data(c))).convert("RGBA")
        r = c["params"]["resize"]
        w, h = fit(im.width, im.height, r)
        if (w, h) == im.size:
            return im
        return im.resize((w, h), PILLOW_FILTERS[r.get("filter", "lanczos3")])
    im = Image.open(io.BytesIO(data(c)))
    return im.convert("RGBA")


def vips_run(c):
    if PART == "文字与图片水印":
        return vips_watermark(c)
    if PART in PAGED:
        return paged_run(c)
    if PART in CODECS:
        return codec_run(c)
    if PART == "SVG 栅格化":
        return pyvips.Image.svgload_buffer(data(c), scale=c.get("params", {}).get("scale", 1)).copy_memory()
    if PART == "缩放":
        im = c.get("decoded") or pyvips.Image.new_from_buffer(data(c), "")
        r = c["params"]["resize"]
        w, h = fit(im.width, im.height, r)
        if (w, h) != (im.width, im.height):
            kernel = VIPS_KERNELS[r.get("filter", "lanczos3")]
            alpha = im.hasalpha()
            if alpha:
                im = im.premultiply()
            im = im.resize(w / im.width, vscale=h / im.height, kernel=kernel)
            if alpha:
                im = im.unpremultiply().cast("uchar")
        return im.copy_memory()
    return pyvips.Image.new_from_buffer(data(c), "", access="sequential").copy_memory()


def cairosvg_run(c):
    w = want(c)
    tree = cairosvg.parser.Tree(bytestring=data(c), unsafe=False)
    return cairosvg.surface.PNGSurface(tree, None, 96, output_width=w["width"], output_height=w["height"]).cairo


run = {"pillow": pillow_run, "pyvips": vips_run, "cairosvg": cairosvg_run}.get(CANDIDATE)


def rgba(out):
    if CANDIDATE == "cairosvg":
        out.flush()
        a = np.ndarray(buffer=out.get_data(), dtype=np.uint8, shape=(out.get_height(), out.get_stride() // 4, 4))[:, : out.get_width()]
        a = a[:, :, [2, 1, 0, 3]].astype(np.int64)
        alpha = a[:, :, 3:4]
        a[:, :, :3] = np.where(alpha > 0, (a[:, :, :3] * 255 + alpha // 2) // np.maximum(alpha, 1), 0)
        return a
    if isinstance(out, bytes) and out[:4] == b"RAW0":
        w, h, n = int.from_bytes(out[4:8], "little"), int.from_bytes(out[8:12], "little"), out[12]
        a = np.frombuffer(out[13:], np.uint8).reshape(h, w, n).astype(np.int64)
        if n == 1:
            a = np.concatenate([np.repeat(a, 3, axis=2), np.full((h, w, 1), 255, np.int64)], axis=2)
        if n == 2:
            a = np.concatenate([np.repeat(a[:, :, :1], 3, axis=2), a[:, :, 1:]], axis=2)
        if n == 3:
            a = np.concatenate([a, np.full((h, w, 1), 255, np.int64)], axis=2)
        return a
    if isinstance(out, bytes):
        return np.asarray(Image.open(io.BytesIO(out)).convert("RGBA"), np.int64)
    if CANDIDATE == "pillow":
        return np.asarray(out.convert("RGBA"), np.int64)
    a = np.ndarray(buffer=out.write_to_memory(), dtype=np.uint8, shape=[out.height, out.width, out.bands]).astype(np.int64)
    if out.bands == 1:
        a = np.repeat(a, 3, axis=2)
    if a.shape[2] == 3:
        a = np.concatenate([a, np.full(a.shape[:2] + (1,), 255, np.int64)], axis=2)
    if a.shape[2] == 2:
        a = np.concatenate([np.repeat(a[:, :, :1], 3, axis=2), a[:, :, 1:]], axis=2)
    return a


@functools.cache
def go_regular():
    d = subprocess.run(["go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/image"], check=True, capture_output=True, text=True)
    return os.path.join(d.stdout.strip(), "font", "gofont", "ttfs", "Go-Regular.ttf")


def raw_frame(im):
    return b"RAW0" + im.width.to_bytes(4, "little") + im.height.to_bytes(4, "little") + bytes([len(im.getbands())]) + im.tobytes()


def raw_frames(b):
    out = []
    while len(b) > 13:
        w, h, n = int.from_bytes(b[4:8], "little"), int.from_bytes(b[8:12], "little"), b[12]
        end = 13 + w * h * n
        out.append(b[:end])
        b = b[end:]
    return out


def rust_case(c):
    if PART == "文字与图片水印":
        im = c["decoded"]
        mp = mark_params(c)
        p = {"op": "watermark", "w": im.width, "h": im.height} | {k: mp[k] for k in ("size", "opacity", "position", "margin", "spacing", "angle")}
        if "mark" in c:
            path = os.path.join(workdir(), "mark.png")
            with open(path, "wb") as f:
                f.write(base64.b64decode(c["params"]["mark"]))
            p["mark"] = path
        else:
            p |= {"content": mp["content"].replace(" ", "%20"), "color": mp["color"], "ttf": go_regular()}
            if mp["outline"]:
                p["outline"] = mp["outline"]
        return p, im.tobytes()
    if PART == "EXIF 读写":
        return {"op": "exif", "fmt": c["input"], "edit": int(c.get("edit", False))}, data(c)
    if PART in PAGED:
        pages = ",".join(str(p) for p in c.get("params", {}).get("pages") or [])
        p = {"op": PAGED[PART], "enc": int(out_format(c) == PAGED[PART])}
        if pages:
            p["pages"] = pages
        if c["input"] == PAGED[PART]:
            return p | {"src": PAGED[PART]}, data(c)
        return p | {"src": "raw"}, raw_frame(c["source"])
    if PART == "ICC 转换":
        t = c["params"]["to"]
        d = workdir()
        paths = {}
        for name in ("srgb", t):
            paths[name] = os.path.join(d, name + ".icc")
            with open(paths[name], "wb") as f:
                f.write(GENERATED[name + ".icc"])
        im = c["source"].convert("RGBA")
        return {"op": "icc", "w": im.width, "h": im.height, "src": paths["srgb"], "dst": paths[t], "gray": int(t == "gray")}, im.tobytes()
    if PART == "SVG 栅格化":
        w = want(c)
        return {"op": "svg", "ow": w["width"], "oh": w["height"], "font": go_regular()}, data(c)
    if PART == "缩放":
        im = c.get("decoded") or Image.open(io.BytesIO(data(c))).convert("RGBA")
        r = c["params"]["resize"]
        ow, oh = fit(im.width, im.height, r)
        return {"op": "resize", "w": im.width, "h": im.height, "ow": ow, "oh": oh, "filter": r.get("filter", "lanczos3")}, im.tobytes()
    if PART in CODECS and not decodes(c):
        im = c["source"]
        o = c["params"]["output"]
        return {"op": "encode", "w": im.width, "h": im.height, "ch": len(im.getbands()), "q": int(o.get("quality") or 0) or DEFAULT_QUALITY[CODECS[PART]],
                "lossless": int(bool(o.get("lossless")))}, im.tobytes()
    return {"op": "decode"}, data(c)


DEFAULT_QUALITY = {"jpeg": 85, "png": 0, "webp": 80, "avif": 60, "heic": 60}


def rust_main():
    root = os.path.join("native", "rust")
    subprocess.run(["cargo", "build", "--release", "--locked", "--quiet"], cwd=root, check=True, stdout=sys.stderr)
    cases = select()
    d = workdir()
    for n, c in enumerate(cases):
        p, b = rust_case(c)
        with open(os.path.join(d, f"{n}.case"), "w", encoding="utf-8") as f:
            f.write(" ".join(f"{k}={v}" for k, v in p.items()))
        with open(os.path.join(d, f"{n}.in"), "wb") as f:
            f.write(b)
    out = subprocess.run([os.path.join(root, "target", "release", "image-parts"), CANDIDATE[5:], d], check=True, capture_output=True, text=True)
    for n, c in enumerate(cases):
        with open(os.path.join(d, f"{n}.out"), "rb") as f:
            c["rust_out"] = f.read()
    global run
    run = lambda c: c["rust_out"] or None
    print(f"cases {sum(passed(c) for c in cases)}/{len(cases)}")
    print(out.stdout, end="")


def visible(a):
    out = a.copy()
    out[:, :, :3] = (a[:, :, :3] * a[:, :, 3:4] + 127) // 255
    return out


def pillow_exif(b):
    def text(v):
        if isinstance(v, bytes):
            return v.hex()
        if isinstance(v, tuple):
            return " ".join(text(x) for x in v)
        if hasattr(v, "denominator") and not isinstance(v, int):
            return f"{v.numerator}/{v.denominator}"
        return str(v)

    ex = Image.open(io.BytesIO(b)).getexif()
    out = {("ifd0", t, text(v)) for t, v in ex.items() if t not in (0x8769, 0x8825)}
    out |= {("exif", t, text(v)) for t, v in ex.get_ifd(0x8769).items() if t != 0xA005}
    return out | {("gps", t, text(v)) for t, v in ex.get_ifd(0x8825).items()}


def exif_passed(c):
    got = run(c)
    if not got:
        return False
    if c.get("edit"):
        return pillow_exif(got) == {(t["ifd"], t["tag"], t["value"]) for t in c["exif"]}
    lines = sorted(f'{t["ifd"]}\t{t["tag"]}\t{t["type"]}\t{t["value"]}' for t in c["exif"])
    return got.decode() == "\n".join(lines)


def passed(c):
    if PART == "EXIF 读写":
        return exif_passed(c)
    if PART in PAGED:
        return paged_passed(c)
    try:
        return compare(rgba(run(c)), want(c))
    except Exception:
        return False


def compare(a, w):
    got = visible(a)
    ref = visible(np.asarray(Image.open(io.BytesIO(base64.b64decode(w["ref"]))).convert("RGBA"), np.int64))
    if got.shape != ref.shape:
        return False
    d = np.abs(got - ref)
    if "changed" in w:
        x0, y0, x1, y1 = (int(v) for v in w["changed"])
        diff = d.max(axis=2) > 0
        inside = np.zeros_like(diff)
        inside[y0:y1, x0:x1] = True
        return not (diff & ~inside).any() and (diff & inside).any()
    if "max_diff" in w and d.max() > w["max_diff"]:
        return False
    if "min_psnr" in w:
        mse = float((d[:, :, :3] ** 2).mean())
        if mse > 0 and 10 * math.log10(255 * 255 / mse) < w["min_psnr"]:
            return False
    return True


if CANDIDATE.startswith("rust:"):
    rust_main()
    sys.exit()

cases = select()
if mem:
    for _ in range(100):
        for c in cases:
            run(c)
    del cases
    gc.collect()
    print(f"mem {tracemalloc.get_traced_memory()[0] - before}")
    tracemalloc.stop()
    cases = select()

print(f"cases {sum(passed(c) for c in cases)}/{len(cases)}")

tracemalloc.start()
allocated = 0
for c in cases:
    start = tracemalloc.get_traced_memory()[0]
    tracemalloc.reset_peak()
    run(c)
    allocated += tracemalloc.get_traced_memory()[1] - start
tracemalloc.stop()

count = int(os.environ.get("GEARBENCH_COUNT", "5"))
for _ in range(count):
    n, wall0, cpu0 = 0, time.perf_counter_ns(), time.process_time_ns()
    while time.perf_counter_ns() - wall0 < 1_000_000_000:
        for c in cases:
            run(c)
        n += len(cases)
    wall, cpu = time.perf_counter_ns() - wall0, time.process_time_ns() - cpu0
    print(f"value {wall / n:.0f} {cpu / n:.0f} {allocated / len(cases):.0f}")
