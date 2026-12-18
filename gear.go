package image

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"

	"github.com/go-text/typesetting/font"
	"golang.org/x/image/font/gofont/goregular"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
	"github.com/ZhijieGears/image/resvg"
)

//go:embed gear.yaml
var Manifest []byte

type Gear struct {
	env   ops.Env
	font  func() (*font.Font, error)
	color func() (colorUnit, error)
}

type svgUnit struct {
	r       *resvg.Renderer
	missing error
}

type colorUnit struct {
	c       *ops.Color
	missing error
}

var _ gen.Handler = (*Gear)(nil)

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
	g := &Gear{env: ops.Env{Limits: l}, font: gearkit.Unit(units, "font", ops.LoadFont)}
	svg := gearkit.Unit(units, "resvg", func() (svgUnit, error) {
		b, err := data.File("resvg")
		if errors.Is(err, datapack.ErrMissing) {
			return svgUnit{missing: err}, nil
		}
		if err != nil {
			return svgUnit{}, err
		}
		r, err := resvg.New(b, goregular.TTF, runtime.GOMAXPROCS(0))
		return svgUnit{r: r}, err
	})
	g.env.SVG = func() (*resvg.Renderer, error) {
		u, err := svg()
		if err == nil && u.missing != nil {
			err = u.missing
		}
		return u.r, err
	}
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

func (g *Gear) Convert(ctx context.Context, req *gen.ConvertRequest) (*gen.ConvertOK, error) {
	out := make([]gen.ImagesResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Convert(ctx, req, b, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.ConvertOK{Results: out}, nil
}

func (g *Gear) Transform(ctx context.Context, req *gen.TransformRequest) (*gen.TransformOK, error) {
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Transform(ctx, req, b, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.TransformOK{Results: out}, nil
}

func (g *Gear) Compress(ctx context.Context, req *gen.CompressRequest) (*gen.CompressOK, error) {
	out := make([]gen.CompressResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Compress(ctx, req, b, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.CompressOK{Results: out}, nil
}

func (g *Gear) Stitch(ctx context.Context, req *gen.StitchRequest) (*gen.StitchOK, error) {
	out := make([]gen.StitchResult, len(req.Groups))
	for i, grp := range req.Groups {
		r, err := ops.Stitch(ctx, req, grp.Images, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.StitchOK{Results: out}, nil
}

func (g *Gear) ReadMetadata(ctx context.Context, req *gen.ReadMetadataRequest) (*gen.ReadMetadataOK, error) {
	out := make([]gen.MetadataResult, len(req.Images))
	for i, b := range req.Images {
		out[i] = ops.ReadMetadata(ctx, b, g.env)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.ReadMetadataOK{Results: out}, nil
}

func (g *Gear) WriteMetadata(ctx context.Context, req *gen.WriteMetadataRequest) (*gen.WriteMetadataOK, error) {
	edits, err := ops.ExifEdits(req.Exif)
	if err != nil {
		return nil, err
	}
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		out[i] = ops.WriteMetadata(ctx, edits, req.Xmp, b, g.env)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.WriteMetadataOK{Results: out}, nil
}

func (g *Gear) StripMetadata(ctx context.Context, req *gen.StripMetadataRequest) (*gen.StripMetadataOK, error) {
	out := make([]gen.StripResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.StripMetadata(ctx, req, b, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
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
		r, err := ops.ConvertColor(ctx, req, cu.c, target, b, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return &gen.ConvertColorOK{Results: out}, nil
}

func (g *Gear) Watermark(ctx context.Context, req *gen.WatermarkRequest) (*gen.WatermarkOK, error) {
	def, err := g.font()
	if err != nil {
		return nil, err
	}
	mark, err := ops.NewMark(ctx, req, def, g.env)
	if err != nil {
		return nil, err
	}
	out := make([]gen.ImageResult, len(req.Images))
	for i, b := range req.Images {
		r, err := ops.Watermark(ctx, req, mark, b, g.env)
		if err != nil {
			return nil, err
		}
		out[i] = r
		if err := ctx.Err(); err != nil {
			return nil, err
		}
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
