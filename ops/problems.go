package ops

import "github.com/ZhijieGears/image/gen"

// ogen v1.27.0 generates no constants for an x-extensible-enum.
const (
	ProblemFormat      gen.ValueProblem = "format"
	ProblemCorrupt     gen.ValueProblem = "corrupt"
	ProblemUnsupported gen.ValueProblem = "unsupported"
	ProblemBytes       gen.ValueProblem = "bytes"
	ProblemPixels      gen.ValueProblem = "pixels"
	ProblemPages       gen.ValueProblem = "pages"
	ProblemPage        gen.ValueProblem = "page"
	ProblemUnsafe      gen.ValueProblem = "unsafe"
	ProblemCrop        gen.ValueProblem = "crop"
	ProblemTarget      gen.ValueProblem = "target"
	ProblemMetadata    gen.ValueProblem = "metadata"
	ProblemOutput      gen.ValueProblem = "output"
)

var Problems = []gen.ValueProblem{
	ProblemFormat, ProblemCorrupt, ProblemUnsupported, ProblemBytes, ProblemPixels,
	ProblemPages, ProblemPage, ProblemUnsafe, ProblemCrop, ProblemTarget, ProblemMetadata, ProblemOutput,
}

const (
	InJPEG gen.InputFormat = "jpeg"
	InPNG  gen.InputFormat = "png"
	InWebP gen.InputFormat = "webp"
	InAVIF gen.InputFormat = "avif"
	InHEIC gen.InputFormat = "heic"
	InTIFF gen.InputFormat = "tiff"
	InBMP  gen.InputFormat = "bmp"
	InRaw  gen.InputFormat = "raw"
	InSVG  gen.InputFormat = "svg"
)

var InputFormats = []gen.InputFormat{InJPEG, InPNG, InWebP, InAVIF, InHEIC, InTIFF, InBMP, InRaw, InSVG}

const (
	RemovedExif      = "exif"
	RemovedGPS       = "gps"
	RemovedXMP       = "xmp"
	RemovedIPTC      = "iptc"
	RemovedICC       = "icc"
	RemovedComment   = "comment"
	RemovedText      = "text"
	RemovedThumbnail = "thumbnail"
	RemovedOther     = "other"
)

var Removed = []string{
	RemovedExif, RemovedGPS, RemovedXMP, RemovedIPTC, RemovedICC, RemovedComment, RemovedText,
	RemovedThumbnail, RemovedOther,
}

// Problem is a reason one image cannot be used; the operation reports it in that image's result.
type Problem struct {
	Value  gen.ValueProblem
	Detail string
}

func (p *Problem) Error() string { return string(p.Value) + ": " + p.Detail }

func problem(v gen.ValueProblem, detail string) *Problem { return &Problem{Value: v, Detail: detail} }

// RequestError is a request that cannot be processed at all.
type RequestError struct{ Detail string }

func (e *RequestError) Error() string { return e.Detail }
