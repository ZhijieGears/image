package inputs

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/ZhijieGears/image/gen"
	"github.com/ZhijieGears/image/ops"
)

type ExifTag struct {
	IFD   string `json:"ifd"`
	Name  string `json:"name"`
	Tag   int    `json:"tag"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ExifTags are the tags of the read case "jpeg with EXIF (GPS), XMP and an ICC profile" of readMetadata.json; tag
// numbers and types as Exif 3.0 gives them.
var ExifTags = []ExifTag{
	{"ifd0", "Make", 271, "ascii", "GearCam"},
	{"ifd0", "Model", 272, "ascii", "Model 1"},
	{"ifd0", "Orientation", 274, "short", "6"},
	{"ifd0", "Software", 305, "ascii", "make_cases.py"},
	{"exif", "ExposureTime", 33434, "rational", "1/125"},
	{"exif", "PhotographicSensitivity", 34855, "short", "200"},
	{"exif", "DateTimeOriginal", 36867, "ascii", "2026:12:05 10:20:30"},
	{"gps", "GPSLatitudeRef", 1, "ascii", "N"},
	{"gps", "GPSLatitude", 2, "rational", "31/1 13/1 30/1"},
	{"gps", "GPSLongitudeRef", 3, "ascii", "E"},
	{"gps", "GPSLongitude", 4, "rational", "121/1 28/1 12/1"},
	{"gps", "GPSAltitudeRef", 5, "byte", "00"},
	{"gps", "GPSAltitude", 6, "rational", "25/2"},
}

func ExifWritten() []ExifTag {
	out := []ExifTag{}
	for _, t := range ExifTags {
		if t.Name != "Make" {
			out = append(out, t)
		}
	}
	return append(out, ExifTag{"ifd0", "Artist", 315, "ascii", "Ada"})
}

func ExifJPEG() []byte {
	var sets []gen.ExifSet
	for _, t := range ExifTags {
		sets = append(sets, gen.ExifSet{Ifd: gen.NewOptExifSetIfd(gen.ExifSetIfd(t.IFD)), Tag: t.Name, Value: gen.NewOptNilString(t.Value)})
	}
	edits, err := ops.ExifEdits(sets)
	if err != nil {
		panic(err)
	}
	r := ops.WriteMetadata(context.Background(), edits, gen.OptString{}, base64.StdEncoding.EncodeToString(JPEG()), ops.Env{Limits: ops.DefaultLimits()})
	img, ok := r.Image.Get()
	if !ok {
		panic(fmt.Sprint(r.Problems))
	}
	b, err := base64.StdEncoding.DecodeString(img.Data)
	if err != nil {
		panic(err)
	}
	return b
}

func TagList(ts []ExifTag) []any {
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
