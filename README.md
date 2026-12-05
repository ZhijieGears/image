# image

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。
- 各语言的实现都要通过的用例：`tests/cases/<操作>.json`，一个操作一个文件（`operation`、`cases`）。每个用例是一批里的一项：`params` 是整批共用的参数，`gear_test.go` 的 `batch` 写明哪几个字段组成请求里的一项（`a_text:a` 把用例的 `a_text` 放进那一项的 `a`），其余字段是这一项的结果；`batch` 的字段为空时，用例的 `request` 是整个请求，其余字段是整个响应。`note` 是用例的说明，不参与比较。同一组 `params` 的用例合成一批发出，超过契约里那个字段的 `maxItems` 时分成几批。
- Go：`github.com/ZhijieGears/image`；`image.New(数据目录, 配置)` 实现生成的 `gen.Handler`，launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。操作的错误响应引用契约里的 `#/components/responses/Problem`，`Gear.NewError` 用 `gearkit.ProblemFor` 填它。
- 单独运行：`gear-image serve --socket PATH` 或 `--port N`，有数据时加 `--data DIR`，有模型时加 `--models DIR`，配置用 `--config FILE`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 加载单位：水印的默认字体 `font`（Go Regular，随 `golang.org/x/image` 带来），颜色引擎 `lcms2`（编译 `lcms2.wasm` 并写出内置的 ICC）。默认启动时全部加载；配置 `lazy`（例如 `{"lazy":["lcms2"]}`）列出的单位第一次用到时才加载，测试在两种方式下各跑一遍。没有 `lcms2.wasm` 时 `convertColor` 返回 `gear.data_missing`，别的操作照常。

功能目录分给这个 Gear 的功能：

- 格式转换：HEIC/HEIF、WebP、AVIF、多页 TIFF、BMP、RAW、SVG 栅格化
- 缩放、裁剪、缩略图、按 EXIF 方向旋转
- 压缩到目标大小
- 多图拼接、长图
- EXIF、XMP 的读写与清除
- 颜色空间与 ICC 转换
- 可见水印叠加

每个功能做到了哪一步、依据哪些标准与法规、五类候选找到了什么、比过哪些、选了哪个：[`candidates.yaml`](candidates.yaml)（写法见 devkit 的 README）。

## 图片的传递与限制

- 图片在请求与结果里都是 base64 的整个文件，与 barcode、office 一样；gearkit 还没有文件存储的引用。
- 解码之前先按文件头声明的尺寸核对配置的上限（`limits.file_bytes`、`pixels`、`side`、`pages`，默认值见契约），声明巨大画面的小文件不花任何解码的代价；PNG 的压缩元数据块解压最多 16 MiB。请求不能放宽上限。
- 一张图的问题写在它自己的结果里（`problems`），不让整批失败；整个请求不能处理（参数矛盾、EXIF 标签名不认识）才是 `gear.invalid_request`。

## 解码、处理与编码

- 处理一律在 8 位预乘的 RGBA 上做，16 位与 10 位的输入读进来按 8 位处理。
- 解码：JPEG 用 gen2brain/jpegn（Catmull-Rom 色度上采样；Go 的 image/jpeg 只做最近邻，在测试图上比 libjpeg-turbo 低约 4 dB），WebP 用 gen2brain/vpx（x/image/webp 低约 8 dB），AVIF 用 gen2brain/gav1d，HEIC 用 gen2brain/h265，PNG 用 gen2brain/pngn，TIFF 与 BMP 用 x/image；多页 TIFF 跳过缩小的子图。RAW 只取相机内嵌的最大 JPEG 预览（现在的相机是全尺寸的），不做去马赛克。
- 编码：JPEG、PNG、WebP、AVIF、HEIC 用上面同一组库（JPEG 的 jpegn 比标准库快约 5 倍、文件一样大），TIFF 是自己写的 Deflate 加水平差分的多页文件，BMP 用 x/image。各格式能容下的最大边长不够时报 `output`。`lossless` 只给 WebP；AVIF 与 HEIC 要 `lossless` 报 `unsupported`：gav1d 与 h265 只能按 YCbCr 存（不能写 RGB 的 identity 矩阵），最细的量化下 1920×1280 的照片也只有约 53–54 dB，要最好的结果用质量 100。
- 缩放照 Pillow 12.1.1 的 `ImagingResample` 移植（22 位定点，先横后竖，缩放后颜色不超过透明度），结果与 Pillow 逐像素一致；EXIF 方向 1–8 与 Pillow 的 `exif_transpose` 一致，裁剪在转正后的画面上。
- 压缩到目标大小：在质量区间里二分；最低质量仍超时从原图按 1/√2 逐步缩小。

## 元数据与颜色

- 输出总是带着 ICC（格式能容下时）；EXIF 与 XMP 只在 `keep_metadata` 时带，EXIF 只留描述性的标签、转正后方向写 1、不带缩略图。
- `writeMetadata` 与 `stripMetadata` 对 JPEG、PNG、WebP 只改元数据、像素的字节不动；JPEG 里一个 APP1 放不下的 EXIF 或 XMP（超过 64 KiB）报 `metadata`，不写扩展 XMP。
- 颜色转换用 Little CMS 2.20，编成 WebAssembly 的原始文件 `lcms2.wasm`，由 wazero 在进程内运行，实例最多 `GOMAXPROCS` 个。配方在 `data/recipes.go`（钉住 lcms2 发布包与 wasi-sdk 34 的 sha256），`data/lcms2/build.sh` 编 `data/lcms2/glue.c`，结果要等于清单里的 sha256；本地 `go run ./data/build build lcms2 DIR` 编出并放进缓存，发布打标签 `data/lcms2/2.20`。内置的 sRGB、Display P3、Adobe RGB 与灰度由 lcms2 生成。

## SVG

- 栅格化用 resvg 0.50.0，编成 WebAssembly 的原始文件 `resvg.wasm`，由 wazero 在进程内运行（`resvg/`，实例池在 `wasmpool/`，与 lcms2 共用）；没有它时 svg 输入报 `unsupported`，别的格式照常。
- 安全：有文档类型声明的文档报 `unsafe`（Go 这边在交给 resvg 之前查，排除实体展开与外部实体）；`<image>` 只画内嵌的 PNG、JPEG、GIF、WebP，文件名、网址与内嵌的 SVG 一律不取；脚本与动画不运行。文字只用 Go Regular（`golang.org/x/image/font/gofont/goregular`，每个实例启动时交给 resvg），别的字体名都落到它。尺寸按文档的 CSS 像素乘 `scale`，先核对上限再画。
- 构建：`data/resvg` 是一个只导出 C ABI 的 Rust 库（`src/lib.rs`），`Cargo.lock` 钉住全部 crate；配方 `data/recipes.go` 钉住 Rust 1.99.1 各平台的工具链与 `Cargo.lock` 里每个 `.crate` 的 sha256，`data/resvg/build.sh` 离线编出，结果要等于配方钉住的 sha256（两次构建逐字节相同）。`go run ./data/build build resvg DIR` 编出并放进缓存；发布打标签 `data/resvg/0.50.0`。crate 的许可都是 MIT、Apache-2.0、BSD、Zlib 一类，yoke 与 zerofrom 是 Unicode-3.0。

## 用例

`tests/cases/` 由 `tests/gen/make_cases.py` 生成（Pillow 12.1.1、pillow-heif 1.8.1、numpy；`python -I tests/gen/make_cases.py`，同一环境下逐字节重现）。有损格式的期望是原图的像素，容差是参照解码器（Pillow 带的 libjpeg-turbo、libwebp、libavif，pillow-heif 带的 libde265）还原同一文件的 PSNR 减 1 dB；无损的逐字节比；缩放与方向与 Pillow 的结果比。炸弹与坏文件（声明巨大尺寸的 PNG、WebP，101 页的 TIFF，截断的文件）也在用例里。比较的代码在 `imagecheck/`，测试与 bench 共用。

## 候选与选择

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`。`bench/compare/parts.go` 列出每个部分的用例与 Go 的对比程序跑的候选（还在竞争、有的用例不过的写 `Same: true`），别的语言按原生方式量的候选列在 `bench/native.yaml`。图片比不了逐字节，部分的 `Check` 按用例的容差判；用例里的图很小，`Generate` 另加在 bench 里生成的照片大小的输入（`bench/inputs`）。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
