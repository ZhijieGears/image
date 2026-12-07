# export.py writes the outputs of the reference libraries under Pillow on the committed cases, tests/sources/*.json,
# which reference_test.go compares with the cases entry by entry (launchpad docs/platform/gears.md section 2.4: a
# reference in another runtime is kept as its output). Pillow 12.1.1 (its PyPI wheel, with libjpeg-turbo 3.1.3,
# libwebp 1.6.0 and Little CMS 2.17) and pillow-heif 1.8.1 (libheif 1.23.6 with x265 and libde265 1.1.3), as
# tests/sources/pillow/make.py. Run from the repository root, after go run ./geninputs <dir> in bench/ wrote the
# Gear's built-in ICC profiles (Little CMS 2.20 in lcms2.wasm) into <dir>:
#   uv run --no-project --python 3.14 --with pillow==12.1.1 --with pillow-heif==1.8.1 python -I tests/sources/export.py <dir>
import base64
import io
import json
import sys

import PIL
import pillow_heif
from PIL import Image, ImageCms
from PIL import features

pillow_heif.register_heif_opener()
RUNTIME = f"CPython {sys.version.split()[0]}, Pillow {PIL.__version__}"
HEIF_RUNTIME = f"{RUNTIME}, pillow-heif {pillow_heif.__version__}"


def cases(name):
    with open(f"tests/cases/{name}") as f:
        return json.load(f)["cases"]


def png(im):
    if im.mode not in ("RGB", "RGBA", "L"):
        im = im.convert("RGBA" if "A" in im.mode else "RGB")
    buf = io.BytesIO()
    im.save(buf, "PNG")
    return base64.b64encode(buf.getvalue()).decode()


def decode(b):
    im = Image.open(io.BytesIO(b))
    im.load()
    return im


# Cases where the reference's output is known to differ, and why (reference_test.go checks they still differ).
DIFFERS = {
    "jpeg with EXIF orientation 6: turned 90° clockwise": "the decoder gives the pixels as stored; the Gear turns them "
    "by the EXIF orientation (Exif 3.0 tag 0x0112) after decoding, as the contract's auto_orient asks",
    "png to lossless heic: unsupported, its codec stores YCbCr": "x265 in lossless mode writes the image as YCbCr 4:2:0, "
    "so the RGB pixels do not come back exactly; the contract refuses lossless HEIC instead of writing a lossy file",
}


def entry(note, run):
    try:
        e = {"note": note, "images": [png(im) for im in run()]}
    except Exception as ex:  # the reference refusing the input is its output
        e = {"note": note, "error": f"{type(ex).__name__}: {ex}"}
    if note in DIFFERS:
        e["differs"] = DIFFERS[note]
    return e


def write(path, reference, case_file, select, entries):
    out = {"reference": reference, "cases": case_file, "entries": entries}
    if select:
        out["select"] = select
    with open(path, "w") as f:
        json.dump(out, f, indent=1, sort_keys=True, ensure_ascii=False)
        f.write("\n")


def decoder(name, version, fmt, runtime):
    entries = [entry(c["note"], lambda c=c: [decode(base64.b64decode(c["value"]))])
               for c in cases("convert.json") if c.get("input") == fmt]
    settings = f"Image.open and load on the case's {fmt} file, written as PNG in the mode it decodes to; EXIF orientation is not applied"
    write(f"tests/sources/{name.lower().replace(' ', '-')}-convert.json",
          {"name": name, "version": version, "runtime": runtime, "settings": settings}, "convert.json", {"input": fmt}, entries)


def heif():
    def run(c):
        if c.get("input") == "heic":
            return [decode(base64.b64decode(c["value"]))]
        out = c["params"]["output"]
        buf = io.BytesIO()
        decode(base64.b64decode(c["value"])).save(buf, "HEIF", quality=-1 if out.get("lossless") else out["quality"])
        return [decode(buf.getvalue())]

    entries = [entry(c["note"], lambda c=c: run(c)) for c in cases("convert.json")
               if c.get("input") == "heic" or (c.get("params", {}).get("output") or {}).get("format") == "heic"]
    settings = ("heic input: Image.open and load (libde265); heic output: the case's image saved with pillow-heif at the "
                "case's quality (lossless as quality -1, x265) and decoded again; written as PNG")
    write("tests/sources/libheif-convert.json",
          {"name": "libheif", "version": pillow_heif.libheif_version(), "runtime": HEIF_RUNTIME, "settings": settings},
          "convert.json", {"input": "heic", "output": "heic"}, entries)


def lcms(profiles):
    srgb = ImageCms.createProfile("sRGB")

    def run(c):
        to = c["params"]["to"]
        if to == "profile":
            dst = ImageCms.ImageCmsProfile(io.BytesIO(base64.b64decode(c["params"]["profile"])))
        elif to == "srgb":
            dst = srgb
        else:
            dst = ImageCms.ImageCmsProfile(f"{profiles}/{to}.icc")
        im = decode(base64.b64decode(c["value"]))
        if im.mode != "RGB":
            raise ValueError(f"the source is {im.mode}, not sRGB")
        t = ImageCms.buildTransform(srgb, dst, "RGB", "L" if to == "gray" else "RGB",
                                    ImageCms.Intent.RELATIVE_COLORIMETRIC, ImageCms.Flags.BLACKPOINTCOMPENSATION)
        return [ImageCms.applyTransform(im, t)]

    entries = []
    for c in cases("convertColor.json"):
        if c.get("input") == "jpeg":
            entries.append({"note": c["note"], "skip": "a CMYK file without a profile is read as plain ink amounts by the contract's formula; there is no profile to transform from"})
            continue
        entries.append(entry(c["note"], lambda c=c: run(c)))
    settings = ("ImageCms.buildTransform from Pillow's sRGB (cmsCreate_sRGBProfile) to the target, relative colorimetric with "
                "black point compensation (the contract's intent), 8-bit RGB to RGB, or to L for gray; the targets "
                "display-p3, adobe-rgb and gray are the Gear's built-in profiles as lcms2.wasm writes them, profile the "
                "case's own")
    write("tests/sources/little-cms-convertColor.json",
          {"name": "Little CMS", "version": features.version("littlecms2"), "runtime": RUNTIME, "settings": settings},
          "convertColor.json", None, entries)


decoder("libjpeg-turbo", features.version("libjpeg_turbo"), "jpeg", RUNTIME)
decoder("libwebp", features.version("webp"), "webp", RUNTIME)
heif()
lcms(sys.argv[1])
