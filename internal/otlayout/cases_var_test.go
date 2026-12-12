package otlayout_test

import (
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/otlayout"
)

func init() {
	otlayout.InstanceProvider = func(data []byte, face int, vars map[string]float64) ([]int16, func(uint32) int32, otlayout.ContourPointFunc, error) {
		f, err := onefont.Parse(data, onefont.WithFace(face))
		if err != nil {
			return nil, nil, nil, err
		}
		var vs []onefont.Variation
		for tag, v := range vars {
			vs = append(vs, onefont.Variation{Tag: onefont.MakeTag(tag), Value: float32(v)})
		}
		in, err := f.Instance(vs...)
		if err != nil {
			return nil, nil, nil, err
		}
		adv := func(gid uint32) int32 { return in.Advance(onefont.GlyphID(gid)) }
		// No contour point lookup: anchors of format 2 keep their design
		// coordinates, which is what the reference shaper does.
		return in.Coords(), adv, nil, nil
	}
}
