# Native benchmark for devkit v0.14.1 gearbench (bench/native.yaml) on the cases of one part: image_parts.py
# rust:<name> PART builds bench/native/rust, which runs the candidate on the part's cases and prints "value <ns>
# <cpu-ns> <B>" per sample and "mem <bytes>" when GEARBENCH_MEM=1; this script prints "cases <passed>/<total>" from
# the outputs it writes, compared with Pillow 13.0.0 and numpy. The large inputs are the files bench/geninputs writes,
# the same the Go candidates get. Each part is one class below: its cases, the parameters the Rust program gets, and
# how a result passes.
import base64
import functools
import io
import json
import math
import os
import signal
import subprocess
import sys
import tempfile

import numpy as np
from PIL import Image

CANDIDATE, PART = sys.argv[1], sys.argv[2]
# Everything this process writes goes under WORK: Python 3.14's tempfile.TemporaryDirectory removes it when the
# object is finalized at interpreter exit, also after an exception; SIGTERM is turned into SystemExit to get there.
WORK = tempfile.TemporaryDirectory(prefix="image-parts-")
signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
if not CANDIDATE.startswith("rust:"):
    sys.exit(f"no candidate {CANDIDATE}: only rust:<name>")


def workdir():
    return tempfile.mkdtemp(dir=WORK.name)


def cases_of(file):
    with open(os.path.join("..", "tests", "cases", file), encoding="utf-8") as f:
        return json.load(f)["cases"]


@functools.cache
def generated():
    """The files bench/geninputs writes."""
    d = workdir()
    subprocess.run(["go", "run", "./geninputs", d], check=True)
    out = {}
    for name in os.listdir(d):
        with open(os.path.join(d, name), "rb") as f:
            out[name] = f.read()
    return out


def want(c):
    return c["image"] if "image" in c else c["images"][0]


def large(data, ref):
    return {"bytes": data, "image": {"ref": base64.b64encode(ref).decode(), "min_psnr": 30.0}}


def data(c):
    return c["bytes"] if "bytes" in c else base64.b64decode(c["value"])


def b64(b):
    return base64.b64encode(b).decode()


def hex_color(s):
    s = s.lstrip("#")
    return tuple(int(s[i : i + 2], 16) for i in (0, 2, 4))


def open_rgba(c):
    return Image.open(io.BytesIO(data(c))).convert("RGBA")


def rgba(out):
    if out[:4] == b"RAW0":
        w, h, n = int.from_bytes(out[4:8], "little"), int.from_bytes(out[8:12], "little"), out[12]
        a = np.frombuffer(out[13:], np.uint8).reshape(h, w, n).astype(np.int64)
        if n == 1:
            a = np.concatenate([np.repeat(a, 3, axis=2), np.full((h, w, 1), 255, np.int64)], axis=2)
        if n == 2:
            a = np.concatenate([np.repeat(a[:, :, :1], 3, axis=2), a[:, :, 1:]], axis=2)
        if n == 3:
            a = np.concatenate([a, np.full((h, w, 1), 255, np.int64)], axis=2)
        return a
    return np.asarray(Image.open(io.BytesIO(out)).convert("RGBA"), np.int64)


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

    def rust(self, c):
        return {"op": "decode"}, data(c)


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
    DEFAULT_QUALITY = {"jpeg": 85, "png": 0}

    def __init__(self, fmt):
        self.fmt = fmt

    def cases(self, g):
        if self.fmt == "jpeg":
            cs = [c for c in cases_of("convert.json") if output_is("jpeg", c)] + [encode_case(g, 85, False)]
        else:
            cs = [c for c in cases_of("transform.json") if c["note"].startswith("png with EXIF orientation 1")]
            exact = decode_case(g, "source.png")
            exact["image"] = {"ref": exact["image"]["ref"], "max_diff": 0}
            cs += [encode_case(g, 0, True), exact]
        for c in cs:
            if not self.decodes(c):
                c["source"] = self.source(c)
        return cs

    def decodes(self, c):
        return c.get("input") == self.fmt or c.get("encoded")

    def source(self, c):
        """The image to encode: opaque images as RGB, and JPEG laid on the background colour."""
        im = open_rgba(c)
        if im.getextrema()[3][0] == 255:
            im = im.convert("RGB")
        elif self.fmt == "jpeg":
            bg = Image.new("RGBA", im.size, hex_color(c.get("params", {}).get("background", "#ffffff")) + (255,))
            im = Image.alpha_composite(bg, im).convert("RGB")
        im.load()
        return im

    def rust(self, c):
        if self.decodes(c):
            return {"op": "decode"}, data(c)
        im = c["source"]
        o = c["params"]["output"]
        return {"op": "encode", "w": im.width, "h": im.height, "ch": len(im.getbands()), "q": int(o.get("quality") or 0) or self.DEFAULT_QUALITY[self.fmt],
                "lossless": int(bool(o.get("lossless")))}, im.tobytes()


PARTS = {
    "JPEG 解码": Decode(("jpeg to png",), "photo.jpg"),
    "WebP 解码": Decode(("lossy webp", "lossless webp to png"), "photo.webp"),
    "JPEG 编码": Codec("jpeg"),
    "PNG 编解码": Codec("png"),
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


rust_main()
