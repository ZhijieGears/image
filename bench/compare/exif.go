package compare

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ZhijieGears/image/bench/inputs"
	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

func init() {
	Parts = append(Parts, exifPart)
}

func tagList(ts []inputs.ExifTag) []any {
	b, err := json.Marshal(ts)
	if err != nil {
		panic(err)
	}
	var out []any
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

var exifPart = Part{
	Name: "EXIF 读写",
	File: "readMetadata.json",
	Select: func(c map[string]any) bool {
		_, ok := c["exif"]
		return ok && c["valid"] == true
	},
	Input: []string{"value"},
	Generate: func() []map[string]any {
		b := inputs.ExifJPEG()
		return []map[string]any{
			{"bytes": b, "exif": tagList(inputs.ExifTags)},
			{"bytes": b, "edits": true, "exif": tagList(inputs.ExifWritten())},
		}
	},
	Check:      exifSame,
	Candidates: []Candidate{{Name: Own, Footprint: "own-exif", Run: OwnExif}},
}

var exifEdits = func() []ops.ExifEdit {
	e, err := ops.ExifEdits([]gen.ExifSet{
		{Tag: "Artist", Value: gen.NewOptNilString("Ada")},
		{Tag: "Make", Value: gen.OptNilString{Set: true, Null: true}},
	})
	if err != nil {
		panic(err)
	}
	return e
}()

func OwnExif(k map[string]any) any {
	if k["edits"] == true {
		b64, ok := k["b64"].(string)
		if !ok {
			b64 = base64.StdEncoding.EncodeToString(data(k))
			k["b64"] = b64
		}
		r := ops.WriteMetadata(exifEdits, gen.OptString{}, b64, ops.Env{Limits: ops.DefaultLimits()})
		img, ok := r.Image.Get()
		if !ok {
			return nil
		}
		b, err := base64.StdEncoding.DecodeString(img.Data)
		if err != nil {
			return nil
		}
		return b
	}
	s, p := ops.Open(data(k), ops.Env{Limits: ops.DefaultLimits()})
	if p != nil {
		return nil
	}
	x := s.Exif()
	if x == nil {
		return nil
	}
	return ops.ExifTags(x)
}

func exifKeys(tags []gen.ExifTag) []string {
	out := make([]string, len(tags))
	for i, t := range tags {
		out[i] = fmt.Sprintf("%s %d %s %s", t.Ifd, t.Tag, t.Type, t.Value)
	}
	slices.Sort(out)
	return out
}

func exifSame(got any, k map[string]any) bool {
	var tags []gen.ExifTag
	switch g := got.(type) {
	case []gen.ExifTag:
		tags = g
	case []byte:
		s, p := ops.Open(g, ops.Env{Limits: ops.DefaultLimits()})
		if p != nil || s.Exif() == nil {
			return false
		}
		tags = ops.ExifTags(s.Exif())
	default:
		return false
	}
	b, err := json.Marshal(k["exif"])
	if err != nil {
		return false
	}
	var want []gen.ExifTag
	if err := json.Unmarshal(b, &want); err != nil {
		return false
	}
	return slices.Equal(exifKeys(tags), exifKeys(want))
}
