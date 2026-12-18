# image

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。
- 各语言的实现都要通过的用例：`tests/cases/<操作>.json`，一个操作一个文件（`operation`、`cases`）。每个用例是一批里的一项：`params` 是整批共用的参数，`gear_test.go` 的 `batch` 写明哪几个字段组成请求里的一项（`a_text:a` 把用例的 `a_text` 放进那一项的 `a`），其余字段是这一项的结果；`batch` 的字段为空时，用例的 `request` 是整个请求，其余字段是整个响应。`note` 是用例的说明，不参与比较。用例里的数读成 `json.Number`，与结果按数值精确比；读与比只在 `internal/casejson`，`gear_test.go` 与 `bench/` 都用它。同一组 `params` 的用例合成一批发出，超过契约里那个字段的 `maxItems` 时分成几批。
- Go：`github.com/ZhijieGears/image`；`image.New(数据目录, 配置)` 实现生成的 `gen.Handler`，`Open`、`Handler`、`Manifest` 与 `New` 的签名每个 Gear 都一样，launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。操作的错误响应引用契约里的 `#/components/responses/Problem`，`Gear.NewError` 用 `gearkit.ProblemFor` 填它。
- 单独运行：`gear-image serve --socket PATH` 或 `--port N`，有数据时加 `--data DIR`，有模型时加 `--models DIR`，配置用 `--config FILE`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 加载单位：水印的默认字体 `font`（Go Regular，随 `golang.org/x/image` 带来），颜色引擎 `lcms2`（编译 `lcms2.wasm` 并写出内置的 ICC），SVG 栅格化 `resvg`（编译 `resvg.wasm`）。默认启动时全部加载，实测 font 0.5 ms、lcms2 88 ms、resvg 0.96 s，一共约 1.03 s、常驻约 4.5 MB（`candidates.yaml` 的 `load`）；配置 `lazy`（例如 `{"lazy":["lcms2"]}`）列出的单位第一次用到时才加载（只由项目选）。测试在启动时加载的方式下跑全部用例；`gear_test.go` 的 `unitCase` 给每个单位指定一条用到它的用例，`TestLazyUnitsLoadOnFirstUse` 在全懒的 Gear 上跑它，再让 8 个请求同时第一次用到它；CI 带 `-race`。没有 `lcms2.wasm` 时 `convertColor` 返回 `gear.data_missing`，别的操作照常。
- lcms2 与 resvg 经 gearkit 的 WebAssembly 池编译与运行（实例数取 `GOMAXPROCS`）：部署设了 `GEAR_WASM_CACHE`（一个只属于服务账号的目录）时，编出的机器码存在那里，重启后直接读、不再编译；请求的期限（`Gear-Timeout`）到了时，请求立刻返回 `gear.timeout`，`lcms2.wasm`、`resvg.wasm` 里正在跑的调用在后台跑完、那个实例随后丢掉；超过期限一分钟还没跑完的调用算卡住，`/healthz` 回 503（gearkit 的 README，WebAssembly 一节）。
- HEIC 默认不编进来：HEIC 里的 HEVC 要经专利池（[Access Advance](https://accessadvance.com/licensing-programs/hevc-advance/)、[Via LA](https://www.via-la.com/licensing-programs/hevc-vvc/)）取得许可，用不用由项目定。项目要 HEIC 时用构建标签 `heic` 编（`go build -tags heic`，`gear-image` 与引用这个模块的程序都一样），带进 gen2brain/h265；不带标签时读写 HEIC 都报 `unsupported`（`HEIC is not built into this Gear: build it with -tags heic`），别的格式照常。用例里要 HEIC 的那些带 `without: {heic: {…}}`：不带标签时期望的结果（值为 `null` 的字段那时不出现），带标签的测试文件 `heic_test.go` 设 `casejson.Built["heic"]`；`go test` 按不带标签的结果跑；`gear.yaml` 声明了 `build_tags: [heic]`，gearcheck（devkit go/v0.15.0 起）再带 `-tags heic` 跑一遍 lint 与全部测试；h265 是纯 Go，CI 不用另装 C 库；`bench/` 的 HEIC 候选自己带着 gen2brain/h265，按带 HEIC 的结果比。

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
- 解码：JPEG 用 gen2brain/jpegn（Catmull-Rom 色度上采样；Go 的 image/jpeg 只做最近邻，在测试图上比 libjpeg-turbo 低约 4 dB），WebP 用 gen2brain/vpx（x/image/webp 低约 8 dB），AVIF 用 gen2brain/gav1d，HEIC 用 gen2brain/h265（只在带构建标签 `heic` 时），PNG 用 gen2brain/pngn，TIFF 与 BMP 用 x/image；多页 TIFF 跳过缩小的子图。RAW 只取相机内嵌的最大 JPEG 预览（现在的相机是全尺寸的），不做去马赛克。
- 编码：JPEG、PNG、WebP、AVIF、HEIC 用上面同一组库（JPEG 的 jpegn 比标准库快约 5 倍、文件一样大），TIFF 是自己写的 Deflate 加水平差分的多页文件，BMP 用 x/image。各格式能容下的最大边长不够时报 `output`。`lossless` 只给 WebP；AVIF 与 HEIC 要 `lossless` 报 `unsupported`：gav1d 与 h265 只能按 YCbCr 存（不能写 RGB 的 identity 矩阵），最细的量化下 1920×1280 的照片也只有约 53–54 dB，要最好的结果用质量 100。
- 缩放照 Pillow 12.1.1 的 `ImagingResample` 移植（22 位定点，先横后竖，缩放后颜色不超过透明度），结果与 Pillow 逐像素一致；EXIF 方向 1–8 与 Pillow 的 `exif_transpose` 一致，裁剪在转正后的画面上。
- 压缩到目标大小：在质量区间里二分；最低质量仍超时从原图按 1/√2 逐步缩小。

## 元数据与颜色

- 输出总是带着 ICC（格式能容下时）；EXIF 与 XMP 只在 `keep_metadata` 时带，EXIF 只留描述性的标签、转正后方向写 1、不带缩略图。
- `writeMetadata` 与 `stripMetadata` 对 JPEG、PNG、WebP 只改元数据、像素的字节不动；JPEG 里一个 APP1 放不下的 EXIF 或 XMP（超过 64 KiB）报 `metadata`，不写扩展 XMP。
- 颜色转换用 Little CMS 2.20，编成 WebAssembly 的原始文件 `lcms2.wasm`，由 wazero 在进程内运行，实例最多 `GOMAXPROCS` 个。配方在 `data/recipes.go`（钉住 lcms2 发布包与 wasi-sdk 34 的 sha256），`data/lcms2/build.sh` 编 `data/lcms2/glue.c`，结果要等于清单里的 sha256；本地 `go run ./data/build build lcms2 DIR` 编出并放进缓存，发布打标签 `data/lcms2/2.20`。内置的 sRGB、Display P3、Adobe RGB 与灰度由 lcms2 生成。

## SVG

- 栅格化用 resvg 0.50.0，编成 WebAssembly 的原始文件 `resvg.wasm`，由 wazero 在进程内运行（`resvg/`）；没有它时 svg 输入报 `unsupported`，别的格式照常。
- 安全：有文档类型声明的文档报 `unsafe`（Go 这边在交给 resvg 之前查，排除实体展开与外部实体）；`<image>` 只画内嵌的 PNG、JPEG、GIF、WebP，文件名、网址与内嵌的 SVG 一律不取；脚本与动画不运行。文字只用 Go Regular（`golang.org/x/image/font/gofont/goregular`，每个实例启动时交给 resvg），别的字体名都落到它。尺寸按文档的 CSS 像素乘 `scale`，先核对上限再画。
- 构建：`data/resvg` 是一个只导出 C ABI 的 Rust 库（`src/lib.rs`），`Cargo.lock` 钉住全部 crate；配方 `data/recipes.go` 钉住 Rust 1.99.1 各平台的工具链与 `Cargo.lock` 里每个 `.crate` 的 sha256，`data/resvg/build.sh` 离线编出，结果要等于配方钉住的 sha256（两次构建逐字节相同）。`go run ./data/build build resvg DIR` 编出并放进缓存；发布打标签 `data/resvg/0.50.0`。crate 的许可都是 MIT、Apache-2.0、BSD、Zlib 一类，yoke 与 zerofrom 是 Unicode-3.0。

## 用例

- `tests/cases/` 由 `tests/make`（Go 的 `main` 包，`go run ./tests/make tests`）从 `tests/sources/pillow/` 的向量写出，每个用例的 `source` 都是 `reference`，要 HEIC 的再加上 `without: {heic: …}`；`TestGeneratedCasesAreCurrent` 重新生成、逐字节比提交的文件。
- 向量是另一个运行时里的参照（launchpad `docs/platform/gears.md` 2.4 节），只存输出；导出的脚本不提交，见提交 b5eae78 的 `tests/sources/pillow/make.py` 与 `tests/sources/export.py`（运行方式写在各自开头，同一环境下逐字节重现）。每个文件顶层的 `reference` 写明参照、版本、运行时与调用方式。有损格式的期望是原图的像素，容差是参照解码器（Pillow 带的 libjpeg-turbo、libwebp、libavif，pillow-heif 带的 libde265）还原同一文件的 PSNR 减 1 dB；WebP 写出另有“质量 80 不比 libwebp 1.6.0 的保真度低 1 dB 以上”；无损的逐字节比；缩放与方向与 Pillow 的结果比；颜色转换的期望由 numpy 照标准的原色与曲线算出，含转到黑点不是 0 的 profile 时的黑点补偿。炸弹与坏文件（声明巨大尺寸的 PNG、WebP，101 页的 TIFF，截断的文件）也在用例里。比较像素的代码在 `imagecheck/`，测试与 bench 共用。
- `tests/sources/pillow/*.json`：Pillow 12.1.1（CPython 3.14.4、numpy 2.5.5、pillow-heif 1.8.1）写出的输入与期望，`tests/make` 把每一条写成用例。
- 别的参照存在 `tests/sources/` 顶层，`TestReferenceOutputs` 逐条与用例比（参照的输出要满足用例自己的像素比较；已知不同的写明理由；漏的、重复的、没有理由的跳过与已经一致的“不同”都报错）：
  - `libjpeg-turbo-convert.json`：libjpeg-turbo 3.1.3（Pillow 12.1.1）解 `convert.json` 每个 JPEG 输入；一条不同：EXIF 方向 6，解码器给存储的像素，转正在解码之后。
  - `libwebp-convert.json`：libwebp 1.6.0（Pillow 12.1.1）解每个 WebP 输入，全部一致。
  - `libheif-convert.json`：libheif 1.23.6（pillow-heif 1.8.1）解 HEIC 输入、按用例的质量写 HEIC 再解回；一条不同：它的无损模式实际存成 YCbCr 4:2:0，契约拒绝无损 HEIC。
  - `little-cms-convertColor.json`：Little CMS 2.17（Pillow 12.1.1 的 ImageCms，相对比色加黑点补偿，目标是 Gear 内置的 profile）在 `convertColor.json` 上的结果，全部一致；无 profile 的 CMYK 用例跳过（契约按墨量公式换算，没有可转换的 profile）。

## 跟随的上游

选中的库与多久对照一次（看新发布与 OSV 的漏洞；有新版本时升级、跑全部用例，影响到的部分再量）：

| 部分 | 上游 | 多久对照 |
| --- | --- | --- |
| JPEG 解码与编码 | [gen2brain/jpegn](https://github.com/gen2brain/jpegn) | 每月一次 |
| PNG 编解码 | [gen2brain/pngn](https://github.com/gen2brain/pngn) | 每月一次 |
| WebP 解码与编码 | [gen2brain/vpx](https://github.com/gen2brain/vpx) | 每月一次 |
| AVIF 编解码 | [gen2brain/gav1d](https://github.com/gen2brain/gav1d) | 每月一次 |
| HEIC/HEIF 编解码（构建标签 `heic`） | [gen2brain/h265](https://github.com/gen2brain/h265) | 每月一次 |
| TIFF 的读、BMP、缩放用的核 | [golang.org/x/image](https://pkg.go.dev/golang.org/x/image) | 随 Go 的发布，每季度一次 |
| ICC 转换 | [Little CMS](https://github.com/mm2/Little-CMS)（`data/lcms2`，经 wasi-sdk 编成 WASM） | 每季度一次 |
| SVG 栅格化 | [resvg](https://github.com/linebender/resvg)（`data/resvg`，经 Rust 编成 WASM） | 每季度一次 |
| 水印的排版 | [go-text/typesetting](https://github.com/go-text/typesetting) | 每季度一次 |
| 用例的参照 | [Pillow](https://github.com/python-pillow/Pillow)、[pillow-heif](https://github.com/bigcat88/pillow_heif) | 改用例时 |

gen2brain 的几个库更新快、都是纯 Go 的移植，所以每月；Little CMS 与 resvg 改版本要重编数据包、发新的数据标签。

## 候选与选择

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`；报“可以测了”之前跑 `gearbench -check <部分名>…`。`bench/` 的分工：

- `bench/cases`：每个部分的用例（`Sources`），从 `tests/cases/` 选，另加在 bench 里生成的照片大小的输入（`bench/inputs`；用例里的图很小）。
- `bench/adapt/<候选>`：每个候选的 `Prepare`（解输入、建选项、加载 WASM 模块，在计时之外）与 `Run`（计时）；`bench/kit` 是它们共用的解码、编码与读用例的小函数。WASM 形态的候选（libjpeg-turbo、libavif、Little CMS、moxcms、little_exif、resvg）各自带着 `.wasm` 与它的构建脚本。
- `bench/compare/image.go`：每个部分的候选与 `Check`（图片比不了逐字节，按用例的容差判）。
- `bench/footprint/<程序>`：一行 `measure.Run`，量资源占用；没通过适配的候选（launchpad `docs/platform/gears.md` 2.3 节）没有程序、不计时，只跑正确性测试。
- 别的语言按原生方式量的候选列在 `bench/native.yaml`（`bench/native/image_parts.py` 准备用例、判结果，`bench/native/rust` 计时），同样只列通过适配的；没通过的候选以前量的读数留在 `candidates.yaml` 与 `bench/results/`。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
