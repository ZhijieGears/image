package image

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"

	"github.com/go-text/typesetting/font"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	limits ops.Limits
	font   func() (*font.Font, error)
	color  func() (colorUnit, error)
}

type colorUnit struct {
	c       *ops.Color
	missing error
}

var _ gen.Handler = (*Gear)(nil)

// New builds the Gear. Its configuration's limits bound every image (the contract's description). Its load units are
// font, the default watermark font, and lcms2, the colour engine compiled from the raw file lcms2.wasm with the
// built-in profiles.
func New(dataDir string, c gearkit.Config) (*Gear, *gearkit.Units, error) {
	var cfg struct {
		Limits json.RawMessage `json:"limits"`
	}
	if len(c.Raw) > 0 {
		if err := json.Unmarshal(c.Raw, &cfg); err != nil {
			return nil, nil, err
		}
	}
	l, err := ops.ParseLimits(cfg.Limits)
	if err != nil {
		return nil, nil, err
	}
	units := gearkit.NewUnits(c)
	data, err := units.Data(dataDir, Manifest)
	if err != nil {
		return nil, nil, err
	}
	g := &Gear{limits: l, font: gearkit.Unit(units, "font", ops.LoadFont)}
	g.color = gearkit.Unit(units, "lcms2", func() (colorUnit, error) {
		b, err := data.File("lcms2")
		if errors.Is(err, datapack.ErrMissing) {
			return colorUnit{missing: err}, nil
		}
		if err != nil {
			return colorUnit{}, err
		}
		cl, err := ops.NewColor(b, runtime.GOMAXPROCS(0))
		return colorUnit{c: cl}, err
	})
	if err := units.Start(); err != nil {
		return nil, nil, err
	}
	return g, units, nil
}

func Open(dataDir string, c gearkit.Config) (http.Handler, error) {
	g, _, err := New(dataDir, c)
	if err != nil {
		return nil, err
	}
	return Handler(g)
}

func (g *Gear) Convert(_ context.Context, req *gen.ConvertRequest) (*gen.ConvertOK, error) {
	out := make([]gen.ImagesResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Convert(req, b, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.ConvertOK{Results: out}, nil
}

func (g *Gear) Transform(_ context.Context, req *gen.TransformRequest) (*gen.TransformOK, error) {
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Transform(req, b, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.TransformOK{Results: out}, nil
}

func (g *Gear) Compress(_ context.Context, req *gen.CompressRequest) (*gen.CompressOK, error) {
	out := make([]gen.CompressResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Compress(req, b, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.CompressOK{Results: out}, nil
}

func (g *Gear) Stitch(_ context.Context, req *gen.StitchRequest) (*gen.StitchOK, error) {
	out := make([]gen.StitchResult, len(req.Groups))
	for i, grp := range req.Groups {
		r, err := ops.Stitch(req, grp.Images, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.StitchOK{Results: out}, nil
}

func (g *Gear) ReadMetadata(_ context.Context, req *gen.ReadMetadataRequest) (*gen.ReadMetadataOK, error) {
	out := make([]gen.MetadataResult, len(req.Images))
	for i, b := range req.Images {
		out[i] = ops.ReadMetadata(b, g.limits)
	}
	return &gen.ReadMetadataOK{Results: out}, nil
}

func (g *Gear) WriteMetadata(_ context.Context, req *gen.WriteMetadataRequest) (*gen.WriteMetadataOK, error) {
	edits, err := ops.ExifEdits(req.Exif)
	if err != nil {
		return nil, err
	}
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		out[i] = ops.WriteMetadata(edits, req.Xmp, b, g.limits)
	}
	return &gen.WriteMetadataOK{Results: out}, nil
}

func (g *Gear) StripMetadata(_ context.Context, req *gen.StripMetadataRequest) (*gen.StripMetadataOK, error) {
	out := make([]gen.StripResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.StripMetadata(req, b, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.StripMetadataOK{Results: out}, nil
}

func (g *Gear) ConvertColor(ctx context.Context, req *gen.ConvertColorRequest) (*gen.ConvertColorOK, error) {
	cu, err := g.color()
	if err != nil {
		return nil, err
	}
	if cu.missing != nil {
		return nil, cu.missing
	}
	target, err := ops.ColorTarget(ctx, req, cu.c)
	if err != nil {
		return nil, err
	}
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.ConvertColor(ctx, req, cu.c, target, b, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.ConvertColorOK{Results: out}, nil
}

func (g *Gear) Watermark(_ context.Context, req *gen.WatermarkRequest) (*gen.WatermarkOK, error) {
	def, err := g.font()
	if err != nil {
		return nil, err
	}
	mark, err := ops.NewMark(req, def, g.limits)
	if err != nil {
		return nil, err
	}
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Watermark(req, mark, b, g.limits)
		if err != nil {
			return nil, err
		}
		out[i] = r
	}
	return &gen.WatermarkOK{Results: out}, nil
}

func (g *Gear) NewError(ctx context.Context, err error) *gen.ProblemStatusCode {
	var p gearkit.Problem
	if re := (*ops.RequestError)(nil); errors.As(err, &re) {
		p = gearkit.Problem{Status: http.StatusBadRequest, Code: gearkit.CodeInvalidRequest, Detail: re.Detail}
	} else {
		p = gearkit.ProblemFor(ctx, err)
	}
	return &gen.ProblemStatusCode{StatusCode: p.Status, Response: gen.Problem{
		Type: "about:blank", Status: p.Status, Code: p.Code, Retryable: p.Retryable,
		Detail: gen.NewOptString(p.Detail),
	}}
}

func Handler(g *Gear) (http.Handler, error) {
	return gen.NewServer(g,
		gen.WithErrorHandler(gearkit.ErrorHandler),
		gen.WithNotFound(gearkit.NotFound),
		gen.WithMethodNotAllowed(gearkit.MethodNotAllowed),
	)
}
