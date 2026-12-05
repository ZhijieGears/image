# Native benchmark of Pillow 13.0.0 (HEIC through pillow-heif 1.9.0) and pyvips 3.2.0 (libvips 8.18.8 from
# pyvips-binary) on the cases of one part,
# for devkit v0.12.2 gearbench (bench/native.yaml): image_parts.py CANDIDATE PART prints "value <ns> <cpu-ns> <B>"
# per sample, "mem <bytes>" when GEARBENCH_MEM=1, and "cases <passed>/<total>". Allocations come from tracemalloc,
# which sees what Python allocates, not the pixel buffers of the C libraries. The large inputs are the files
# bench/geninputs writes, the same the Go candidates get.
import base64
import gc
import io
import json
import math
import os
import subprocess
import sys
import tempfile
import time
import tracemalloc

import numpy as np
from PIL import Image

CANDIDATE, PART = sys.argv[1], sys.argv[2]
mem = os.environ.get("GEARBENCH_MEM") == "1"
if mem:
    tracemalloc.start()
    before = tracemalloc.get_traced_memory()[0]

if CANDIDATE == "pyvips":
    import pyvips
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
    d = tempfile.mkdtemp()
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
    g = generated()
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
        if CANDIDATE == "pillow":
            big["decoded"] = Image.open(io.BytesIO(big["bytes"])).convert("RGBA")
        else:
            big["decoded"] = pyvips.Image.new_from_buffer(big["bytes"], "").copy_memory()
        return cs + [big]
    if PART in CODECS:
        return codec_cases(g)
    if PART == "SVG 栅格化":
        cs = [c for c in cases_of("convert.json") if c.get("input") == "svg" and c.get("valid")]
        return cs + [{"bytes": g["rects.svg"], "image": {"ref": base64.b64encode(g["rects.png"]).decode(), "max_diff": 0}}]
    sys.exit(f"no part {PART}")


CODECS = {
    "JPEG 编码": "jpeg",
    "PNG 编解码": "png",
    "WebP 编码": "webp",
    "AVIF 编解码": "avif",
    "HEIC/HEIF 编解码": "heic",
}
PILLOW_FORMATS = {"jpeg": "JPEG", "png": "PNG", "webp": "WEBP", "avif": "AVIF", "heic": "HEIF"}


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
    if CANDIDATE == "pillow":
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


PILLOW_FILTERS = {"lanczos3": Image.LANCZOS, "catmull-rom": Image.BICUBIC, "linear": Image.BILINEAR, "nearest": Image.NEAREST}
VIPS_KERNELS = {"lanczos3": "lanczos3", "catmull-rom": "cubic", "linear": "linear", "nearest": "nearest"}


def pillow_run(c):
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


run = pillow_run if CANDIDATE == "pillow" else vips_run


def rgba(out):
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


def visible(a):
    out = a.copy()
    out[:, :, :3] = (a[:, :, :3] * a[:, :, 3:4] + 127) // 255
    return out


def passed(c):
    try:
        got = visible(rgba(run(c)))
    except Exception:
        return False
    w = want(c)
    ref = visible(np.asarray(Image.open(io.BytesIO(base64.b64decode(w["ref"]))).convert("RGBA"), np.int64))
    if got.shape != ref.shape:
        return False
    d = np.abs(got - ref)
    if "max_diff" in w and d.max() > w["max_diff"]:
        return False
    if "min_psnr" in w:
        mse = float((d[:, :, :3] ** 2).mean())
        if mse > 0 and 10 * math.log10(255 * 255 / mse) < w["min_psnr"]:
            return False
    return True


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
