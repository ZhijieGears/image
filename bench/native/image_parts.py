# Native benchmark for devkit v0.12.9 gearbench (bench/native.yaml) on the cases of one part: image_parts.py CANDIDATE
# PART prints "value <ns> <cpu-ns> <B>" per sample, "mem <bytes>" when GEARBENCH_MEM=1, and "cases <passed>/<total>".
# CANDIDATE is pillow (Pillow 13.0.0, HEIC through pillow-heif 1.9.0), pyvips (pyvips 3.2.0, libvips 8.18.8 from
# pyvips-binary), cairosvg, or rust:<name>, which bench/native/rust times. Allocations come from tracemalloc, which
# sees what Python allocates, not the pixel buffers of the C libraries. The large inputs are the files bench/geninputs
# writes, the same the Go candidates get. Each part is one class below: its cases, the timed call of each candidate,
# the parameters the Rust program gets, and how a result passes.
import base64
import functools
import gc
import io
import json
import math
import os
import signal
import subprocess
import sys
import tempfile
import time
import tracemalloc

import numpy as np
from PIL import Image, ImageCms, ImageOps

CANDIDATE, PART = sys.argv[1], sys.argv[2]
# Everything this process writes goes under WORK: Python 3.14's tempfile.TemporaryDirectory removes it when the
# object is finalized at interpreter exit, also after an exception; SIGTERM is turned into SystemExit to get there.
WORK = tempfile.TemporaryDirectory(prefix="image-parts-")
signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))

mem = os.environ.get("GEARBENCH_MEM") == "1"
if mem:
    tracemalloc.start()
    before = tracemalloc.get_traced_memory()[0]

if CANDIDATE == "pyvips":
    import pyvips
if CANDIDATE == "cairosvg":
    import cairosvg.parser
    import cairosvg.surface
if PART == "HEIC/HEIF 编解码":
    import pillow_heif

    pillow_heif.register_heif_opener()


def workdir():
    return tempfile.mkdtemp(dir=WORK.name)


def cases_of(file):
    with open(os.path.join("..", "tests", "cases", file), encoding="utf-8") as f:
        return json.load(f)["cases"]


GENERATED_BYTES = 0


@functools.cache
def generated():
    """The files bench/geninputs writes. They stay loaded, so the resident reading leaves out what they take."""
    global GENERATED_BYTES
    start = tracemalloc.get_traced_memory()[0] if mem else 0
    d = workdir()
    subprocess.run(["go", "run", "./geninputs", d], check=True)
    out = {}
    for name in os.listdir(d):
        with open(os.path.join(d, name), "rb") as f:
            out[name] = f.read()
    if mem:
        GENERATED_BYTES = tracemalloc.get_traced_memory()[0] - start
    return out


@functools.cache
def go_regular():
    d = subprocess.run(["go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/image"], check=True, capture_output=True, text=True)
    return os.path.join(d.stdout.strip(), "font", "gofont", "ttfs", "Go-Regular.ttf")


def want(c):
    return c["image"] if "image" in c else c["images"][0]


def large(data, ref):
    return {"bytes": data, "image": {"ref": base64.b64encode(ref).decode(), "min_psnr": 30.0}}


def data(c):
    return c["bytes"] if "bytes" in c else base64.b64decode(c["value"])


def b64(b):
    return base64.b64encode(b).decode()


def go_round(x):
    return int(math.floor(x + 0.5))


def hex_color(s):
    s = s.lstrip("#")
    return tuple(int(s[i : i + 2], 16) for i in (0, 2, 4))


def out_format(c):
    return c.get("params", {}).get("output", {}).get("format")


def open_rgba(c):
    return Image.open(io.BytesIO(data(c))).convert("RGBA")


def open_vips(b):
    return pyvips.Image.new_from_buffer(b, "").copy_memory()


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


def visible(a):
    out = a.copy()
    out[:, :, :3] = (a[:, :, :3] * a[:, :, 3:4] + 127) // 255
    return out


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


class Part:
    def passed(self, c, got):
        return compare(rgba(got), want(c))


class Decode(Part):
    def __init__(self, notes, photo):
        self.notes, self.photo = notes, photo

    def cases(self, g):
        cs = [c for c in cases_of("convert.json") if c["note"].startswith(self.notes)]
        return cs + [large(g[self.photo], g["source.png"])]

    def pillow(self, c):
        return open_rgba(c)

    def pyvips(self, c):
        return pyvips.Image.new_from_buffer(data(c), "", access="sequential").copy_memory()

    def rust(self, c):
        return {"op": "decode"}, data(c)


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


class Resize(Part):
    PILLOW_FILTERS = {"lanczos3": Image.LANCZOS, "catmull-rom": Image.BICUBIC, "linear": Image.BILINEAR, "nearest": Image.NEAREST}
    VIPS_KERNELS = {"lanczos3": "lanczos3", "catmull-rom": "cubic", "linear": "linear", "nearest": "nearest"}

    def cases(self, g):
        cs = []
        for c in cases_of("transform.json"):
            p = c.get("params", {})
            r = p.get("resize")
            if r and "crop" not in p and r.get("fit") != "cover" and c.get("input") == "png":
                cs.append(c)
        big = {"bytes": g["big.png"], "params": {"resize": {"width": 600, "height": 400, "fit": "fill"}},
               "image": {"ref": b64(g["small.png"]), "min_psnr": 30.0}}
        big["decoded"] = open_vips(big["bytes"]) if CANDIDATE == "pyvips" else open_rgba(big)
        return cs + [big]

    def pillow(self, c):
        im = c.get("decoded") or open_rgba(c)
        r = c["params"]["resize"]
        w, h = fit(im.width, im.height, r)
        if (w, h) == im.size:
            return im
        return im.resize((w, h), self.PILLOW_FILTERS[r.get("filter", "lanczos3")])

    def pyvips(self, c):
        im = c.get("decoded") or pyvips.Image.new_from_buffer(data(c), "")
        r = c["params"]["resize"]
        w, h = fit(im.width, im.height, r)
        if (w, h) != (im.width, im.height):
            alpha = im.hasalpha()
            if alpha:
                im = im.premultiply()
            im = im.resize(w / im.width, vscale=h / im.height, kernel=self.VIPS_KERNELS[r.get("filter", "lanczos3")])
            if alpha:
                im = im.unpremultiply().cast("uchar")
        return im.copy_memory()

    def rust(self, c):
        im = c.get("decoded") or open_rgba(c)
        r = c["params"]["resize"]
        ow, oh = fit(im.width, im.height, r)
        return {"op": "resize", "w": im.width, "h": im.height, "ow": ow, "oh": oh, "filter": r.get("filter", "lanczos3")}, im.tobytes()


def output_is(fmt, c):
    p = c.get("params", {})
    o = p.get("output", {})
    return o.get("format") == fmt and c.get("input") != fmt and c.get("valid") and "resize" not in p and p.get("pages") is None


def encode_case(g, quality, lossless):
    w = {"ref": b64(g["source.png"])}
    if lossless:
        w["max_diff"] = 0
    else:
        w["min_psnr"] = 30.0
    return {"bytes": g["source.png"], "params": {"output": {"quality": quality, "lossless": lossless}}, "image": w}


def decode_case(g, name):
    c = large(g[name], g["source.png"])
    c["encoded"] = True
    return c


class Codec(Part):
    PILLOW_FORMATS = {"jpeg": "JPEG", "png": "PNG", "webp": "WEBP", "avif": "AVIF", "heic": "HEIF"}
    DEFAULT_QUALITY = {"jpeg": 85, "png": 0, "webp": 80, "avif": 60, "heic": 60}

    def __init__(self, fmt):
        self.fmt = fmt

    def cases(self, g):
        fmt = self.fmt
        if fmt == "jpeg":
            cs = [c for c in cases_of("convert.json") if output_is(fmt, c)] + [encode_case(g, 85, False)]
        elif fmt == "png":
            cs = [c for c in cases_of("transform.json") if c["note"].startswith("png with EXIF orientation 1")]
            exact = decode_case(g, "source.png")
            exact["image"] = {"ref": exact["image"]["ref"], "max_diff": 0}
            cs += [encode_case(g, 0, True), exact]
        elif fmt == "webp":
            cs = [c for c in cases_of("convert.json") if output_is(fmt, c)] + [encode_case(g, 80, False), encode_case(g, 0, True)]
        else:
            cs = [c for c in cases_of("convert.json") if c.get("valid") and (c.get("input") == fmt or output_is(fmt, c))]
            cs += [encode_case(g, 60, False), decode_case(g, "photo." + fmt)]
        for c in cs:
            if not self.decodes(c):
                c["source"] = self.source(c)
        return cs

    def decodes(self, c):
        return c.get("input") == self.fmt or c.get("encoded")

    def source(self, c):
        """The image to encode: opaque images as RGB, and JPEG laid on the background colour."""
        h = c.get("params", {}).get("background", "#ffffff")
        if CANDIDATE != "pyvips":
            im = open_rgba(c)
            if im.getextrema()[3][0] == 255:
                im = im.convert("RGB")
            elif self.fmt == "jpeg":
                bg = Image.new("RGBA", im.size, hex_color(h) + (255,))
                im = Image.alpha_composite(bg, im).convert("RGB")
            im.load()
            return im
        im = pyvips.Image.new_from_buffer(data(c), "")
        if self.fmt == "jpeg" and im.hasalpha():
            im = im.flatten(background=list(hex_color(h)))
        return im.copy_memory()

    def output(self, c):
        o = c["params"]["output"]
        return int(o.get("quality", 0)), bool(o.get("lossless", False))

    def pillow(self, c):
        if self.decodes(c):
            return open_rgba(c)
        q, lossless = self.output(c)
        opts = {}
        if self.fmt in ("jpeg", "webp", "avif", "heic") and q:
            opts["quality"] = q
        if self.fmt in ("webp", "heic") and lossless:
            opts["lossless"] = True
        if self.fmt == "avif" and lossless:
            opts["quality"] = 100
        b = io.BytesIO()
        c["source"].save(b, self.PILLOW_FORMATS[self.fmt], **opts)
        return b.getvalue()

    def pyvips(self, c):
        if self.decodes(c):
            return pyvips.Image.new_from_buffer(data(c), "", access="sequential").copy_memory()
        q, lossless = self.output(c)
        im = c["source"]
        if self.fmt == "jpeg":
            return im.jpegsave_buffer(Q=q)
        if self.fmt == "png":
            return im.pngsave_buffer(compression=6, filter="all")
        if self.fmt == "webp":
            return im.webpsave_buffer(Q=q or 75, lossless=lossless)
        return im.heifsave_buffer(Q=q or 50, lossless=lossless, compression="av1" if self.fmt == "avif" else "hevc")

    def rust(self, c):
        if self.decodes(c):
            return {"op": "decode"}, data(c)
        im = c["source"]
        o = c["params"]["output"]
        return {"op": "encode", "w": im.width, "h": im.height, "ch": len(im.getbands()), "q": int(o.get("quality") or 0) or self.DEFAULT_QUALITY[self.fmt],
                "lossless": int(bool(o.get("lossless")))}, im.tobytes()


class Orient(Part):
    def cases(self, g):
        cs = [c for c in cases_of("transform.json") if c.get("valid") and "resize" not in c.get("params", {})]
        big = {"orientation": 6, "params": {"crop": {"left": 100, "top": 50, "width": 1000, "height": 800}},
               "image": {"ref": b64(g["oriented.png"]), "max_diff": 0}}
        big["decoded"] = Image.open(io.BytesIO(g["source.png"])).convert("RGBA")
        return cs + [big]

    def pillow(self, c):
        im = c["decoded"].transpose(Image.Transpose.ROTATE_270) if "decoded" in c else ImageOps.exif_transpose(Image.open(io.BytesIO(data(c))))
        r = c.get("params", {}).get("crop")
        if r:
            im = im.crop((r["left"], r["top"], r["left"] + r["width"], r["top"] + r["height"]))
        return im


class Paged(Part):
    def __init__(self, fmt):
        self.fmt = fmt

    def cases(self, g):
        fmt = self.fmt
        ref = {"ref": b64(g["source.png"]), "max_diff": 0}
        cs = [c for c in cases_of("convert.json") if c.get("valid") and (c.get("input") == fmt or out_format(c) == fmt)]
        cs += [{"bytes": g["source." + fmt], "input": fmt, "image": ref},
               {"bytes": g["source.png"], "input": "png", "params": {"output": {"format": fmt}}, "image": ref}]
        for c in cs:
            if c["input"] != fmt:
                if CANDIDATE == "pyvips":
                    c["source"] = open_vips(data(c))
                else:
                    c["source"] = Image.open(io.BytesIO(data(c)))
                    c["source"].load()
        return cs

    def pages(self, c):
        """The pages of the input as images, or of a non-paged input its one image."""
        if c["input"] != self.fmt:
            return [c["source"]]
        pages = c.get("params", {}).get("pages")
        if CANDIDATE == "pyvips":
            tiff = self.fmt == "tiff"
            n = pyvips.Image.new_from_buffer(data(c), "").get("n-pages") if tiff else 1
            idx = [p - 1 for p in pages] if pages else range(n)
            return [(pyvips.Image.new_from_buffer(data(c), "", page=i) if tiff else pyvips.Image.new_from_buffer(data(c), "")).copy_memory() for i in idx]
        im = Image.open(io.BytesIO(data(c)))
        idx = [p - 1 for p in pages] if pages else range(getattr(im, "n_frames", 1))
        out = []
        for i in idx:
            im.seek(i)
            out.append(im.convert("RGBA"))
        return out

    def pillow(self, c):
        ims = self.pages(c)
        if out_format(c) != self.fmt:
            return ims
        b = io.BytesIO()
        if self.fmt == "bmp":
            first = ims[0]
            if first.mode == "RGBA":
                bg = Image.new("RGBA", first.size, (255, 255, 255, 255))
                first = Image.alpha_composite(bg, first).convert("RGB")
            first.save(b, "BMP")
        else:
            ims[0].save(b, "TIFF", compression="tiff_adobe_deflate", save_all=True, append_images=ims[1:])
        return b.getvalue()

    def pyvips(self, c):
        ims = self.pages(c)
        if out_format(c) != self.fmt:
            return ims
        if self.fmt == "bmp":
            return ims[0].magicksave_buffer(format="bmp")
        im = pyvips.Image.arrayjoin(ims, across=1) if len(ims) > 1 else ims[0]
        if len(ims) > 1:
            im = im.copy()
            im.set_type(pyvips.GValue.gint_type, "page-height", ims[0].height)
        return im.tiffsave_buffer(compression="deflate", predictor="horizontal")

    def rust(self, c):
        p = {"op": self.fmt, "enc": int(out_format(c) == self.fmt)}
        pages = ",".join(str(p) for p in c.get("params", {}).get("pages") or [])
        if pages:
            p["pages"] = pages
        if c["input"] == self.fmt:
            return p | {"src": self.fmt}, data(c)
        return p | {"src": "raw"}, raw_frame(c["source"])

    def passed(self, c, got):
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
        return len(got) == len(ws) and all(compare(g, w) for g, w in zip(got, ws))


class ICC(Part):
    TARGETS = ["display-p3", "adobe-rgb", "gray"]

    def cases(self, g):
        self.g = g
        cs = [c for c in cases_of("convertColor.json") if c.get("valid") and c.get("input") == "png" and (c["params"].get("to") in self.TARGETS or c["params"].get("to") == "profile")]
        for t in self.TARGETS:
            cs.append({"bytes": g["source.png"], "params": {"to": t}, "image": {"ref": b64(g[t + ".png"]), "max_diff": 4 if t == "gray" else 2}})
        for c in cs:
            c["source"] = Image.open(io.BytesIO(data(c))).convert("RGB")
            c["source"].load()
        return cs

    @functools.cache
    def profile(self, name):
        return ImageCms.ImageCmsProfile(io.BytesIO(self.g[name + ".icc"]))

    def target(self, c):
        """The destination profile: a built-in one, or the one the case gives."""
        t = c["params"]["to"]
        return base64.b64decode(c["params"]["profile"]) if t == "profile" else self.g[t + ".icc"]

    def pillow(self, c):
        t = c["params"]["to"]
        dst = ImageCms.ImageCmsProfile(io.BytesIO(self.target(c)))
        return ImageCms.profileToProfile(c["source"], self.profile("srgb"), dst, renderingIntent=1, outputMode="L" if t == "gray" else "RGB",
                                         flags=ImageCms.Flags.BLACKPOINTCOMPENSATION)

    def rust(self, c):
        t = c["params"]["to"]
        d = workdir()
        paths = {}
        for name, b in (("srgb", self.g["srgb.icc"]), (t, self.target(c))):
            paths[name] = os.path.join(d, name + ".icc")
            with open(paths[name], "wb") as f:
                f.write(b)
        im = c["source"].convert("RGBA")
        return {"op": "icc", "w": im.width, "h": im.height, "src": paths["srgb"], "dst": paths[t], "gray": int(t == "gray")}, im.tobytes()


class SVG(Part):
    def cases(self, g):
        cs = [c for c in cases_of("convert.json") if c.get("input") == "svg" and c.get("valid")]
        return cs + [{"bytes": g["rects.svg"], "image": {"ref": b64(g["rects.png"]), "width": 1200, "height": 800, "max_diff": 0}}]

    def pyvips(self, c):
        return pyvips.Image.svgload_buffer(data(c), scale=c.get("params", {}).get("scale", 1)).copy_memory()

    def cairosvg(self, c):
        w = want(c)
        tree = cairosvg.parser.Tree(bytestring=data(c), unsafe=False)
        return cairosvg.surface.PNGSurface(tree, None, 96, output_width=w["width"], output_height=w["height"]).cairo

    def rust(self, c):
        w = want(c)
        return {"op": "svg", "ow": w["width"], "oh": w["height"], "font": go_regular()}, data(c)


class Exif(Part):
    def cases(self, g):
        tags = json.loads(g["exif.json"])
        cs = [c for c in cases_of("readMetadata.json") if c.get("valid") and "exif" in c]
        return cs + [{"bytes": g["photo-exif.jpg"], "input": "jpeg", "exif": tags["read"]},
                     {"bytes": g["photo-exif.jpg"], "input": "jpeg", "edit": True, "exif": tags["written"]}]

    def rust(self, c):
        return {"op": "exif", "fmt": c["input"], "edit": int(c.get("edit", False))}, data(c)

    @staticmethod
    def pillow_tags(b):
        """The Exif of a written file as Pillow reads it: (ifd, tag, value) in the notation of the Gear's ExifTag."""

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

    def passed(self, c, got):
        if not got:
            return False
        if c.get("edit"):
            return self.pillow_tags(got) == {(t["ifd"], t["tag"], t["value"]) for t in c["exif"]}
        lines = sorted(f'{t["ifd"]}\t{t["tag"]}\t{t["type"]}\t{t["value"]}' for t in c["exif"])
        return got.decode() == "\n".join(lines)


class Watermark(Part):
    def cases(self, g):
        cs = [c for c in cases_of("watermark.json") if c.get("valid")]
        cs += [c | {"bytes": g["source.png"]} for c in json.loads(g["watermark.json"])]
        for c in cs:
            m = c["params"].get("mark")
            if CANDIDATE == "pyvips":
                c["decoded"] = open_vips(data(c))
                if m:
                    v = pyvips.Image.new_from_buffer(base64.b64decode(m), "")
                    c["mark"] = (v if v.hasalpha() else v.bandjoin_const(255)).copy_memory()
            else:
                c["decoded"] = open_rgba(c)
                if m:
                    c["mark"] = Image.open(io.BytesIO(base64.b64decode(m))).convert("RGBA")
        return cs

    @staticmethod
    def params(c):
        p = c["params"]
        t = p.get("text") or {}
        return {"size": p.get("size", 0.25), "opacity": p.get("opacity", 0.5), "position": p.get("position", "bottom-right"),
                "margin": p.get("margin", 0.02), "spacing": p.get("spacing", 1), "angle": p.get("angle", 0),
                "content": t.get("content"), "color": t.get("color", "#ffffff"), "outline": t.get("outline")}

    @staticmethod
    def places(W, H, sw, sh, p):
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

    @staticmethod
    @functools.cache
    def pillow_font(size):
        from PIL import ImageFont

        return ImageFont.truetype(go_regular(), size)

    def pillow(self, c):
        from PIL import ImageDraw

        p = self.params(c)
        base = c["decoded"].copy()
        width = p["size"] * base.width
        if "mark" in c:
            m = c["mark"]
            stamp = m.resize((max(1, go_round(width)), max(1, go_round(width * m.height / m.width))), Image.LANCZOS)
        else:
            size = 100 * width / self.pillow_font(100).getlength(p["content"])
            font = self.pillow_font(size)
            ascent, descent = font.getmetrics()
            pad = max(1, go_round(size / 20)) if p["outline"] else 0
            stamp = Image.new("RGBA", (math.ceil(width + 2 * pad), math.ceil(ascent + descent + 2 * pad)))
            ImageDraw.Draw(stamp).text((pad, pad), p["content"], font=font, fill=hex_color(p["color"]),
                                       stroke_width=pad, stroke_fill=hex_color(p["outline"]) if p["outline"] else None)
        if p["angle"]:
            stamp = stamp.rotate(p["angle"], Image.BILINEAR, expand=True)
        stamp.putalpha(stamp.getchannel("A").point(lambda v: go_round(v * p["opacity"])))
        for x, y in self.places(base.width, base.height, stamp.width, stamp.height, p):
            sx, sy = max(0, -x), max(0, -y)
            part = stamp.crop((sx, sy, min(stamp.width, base.width - x), min(stamp.height, base.height - y)))
            base.alpha_composite(part, (x + sx, y + sy))
        return base

    def pyvips(self, c):
        p = self.params(c)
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
        places = self.places(base.width, base.height, stamp.width, stamp.height, p)
        return base.composite([stamp] * len(places), "over", x=[x for x, _ in places], y=[y for _, y in places]).cast("uchar").copy_memory()

    def rust(self, c):
        im = c["decoded"]
        mp = self.params(c)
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


PARTS = {
    "JPEG 解码": Decode(("jpeg to png",), "photo.jpg"),
    "WebP 解码": Decode(("lossy webp", "lossless webp to png"), "photo.webp"),
    "缩放": Resize(),
    "JPEG 编码": Codec("jpeg"),
    "PNG 编解码": Codec("png"),
    "WebP 编码": Codec("webp"),
    "AVIF 编解码": Codec("avif"),
    "HEIC/HEIF 编解码": Codec("heic"),
    "裁剪与方向": Orient(),
    "TIFF 编解码": Paged("tiff"),
    "BMP 编解码": Paged("bmp"),
    "ICC 转换": ICC(),
    "SVG 栅格化": SVG(),
    "EXIF 读写": Exif(),
    "文字与图片水印": Watermark(),
}
if PART not in PARTS:
    sys.exit(f"no part {PART}")
SPEC = PARTS[PART]


def select():
    return SPEC.cases(generated())


def passed(c, run):
    try:
        return SPEC.passed(c, run(c))
    except Exception:
        return False


def rust_main():
    root = os.path.join("native", "rust")
    subprocess.run(["cargo", "build", "--release", "--locked", "--quiet"], cwd=root, check=True, stdout=sys.stderr)
    cases = select()
    d = workdir()
    for n, c in enumerate(cases):
        p, b = SPEC.rust(c)
        with open(os.path.join(d, f"{n}.case"), "w", encoding="utf-8") as f:
            f.write(" ".join(f"{k}={v}" for k, v in p.items()))
        with open(os.path.join(d, f"{n}.in"), "wb") as f:
            f.write(b)
    out = subprocess.run([os.path.join(root, "target", "release", "image-parts"), CANDIDATE[5:], d], check=True, capture_output=True, text=True)
    outs = []
    for n in range(len(cases)):
        with open(os.path.join(d, f"{n}.out"), "rb") as f:
            outs.append(f.read() or None)
    print(f"cases {sum(passed(c, lambda _, o=o: o) for c, o in zip(cases, outs))}/{len(cases)}")
    print(out.stdout, end="")


if CANDIDATE.startswith("rust:"):
    rust_main()
    sys.exit()

candidate_run = getattr(SPEC, CANDIDATE)


def run(c):
    """One call; a case the candidate fails by raising (it fails fit, launchpad docs/platform/gears.md section 2.3)
    counts as a failed case and does not stop the readings."""
    try:
        return candidate_run(c)
    except Exception:
        return None


cases = select()
if mem:
    for _ in range(100):
        for c in cases:
            run(c)
    del cases, c
    gc.collect()
    print(f"mem {tracemalloc.get_traced_memory()[0] - before - GENERATED_BYTES}")
    tracemalloc.stop()
    cases = select()

print(f"cases {sum(passed(c, run) for c in cases)}/{len(cases)}")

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
