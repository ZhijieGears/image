package kit

type SVGJob struct {
	Doc  []byte
	W, H int
}

func PrepareSVG(k map[string]any) any {
	w := Map(k["image"])
	if w == nil {
		ws, _ := k["images"].([]any)
		if len(ws) > 0 {
			w = Map(ws[0])
		}
	}
	return SVGJob{Data(k), int(Num(w["width"])), int(Num(w["height"]))}
}
