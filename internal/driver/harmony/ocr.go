package harmony

import (
	"image"
	"image/draw"
	"reflect"
	"strings"

	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/ocr"
	"github.com/DIYgod/pinky/internal/screen"
)

func rectImage(r screen.Rect) image.Rectangle {
	if r.Empty() {
		return image.Rectangle{}
	}
	return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H)
}

func area(r image.Rectangle) int { return r.Dx() * r.Dy() }

// A missing icon label does not mean that the application lacks text
// semantics. Look for a sparse focused window or a sizable Web/Canvas/
// XComponent region with little structured text, as on Android.
func detectOCRAreas(root *uiNode, s *screen.Screen, focus string) []image.Rectangle {
	full := image.Rect(0, 0, s.Width, s.Height)
	if full.Empty() {
		return nil
	}
	clip := rectImage(bounds(root.Attrs["bounds"])).Intersect(full)
	if clip.Empty() {
		clip = full
	}
	count := func(r image.Rectangle) int {
		type labelKey struct {
			label string
			x, y  int
		}
		seen := map[labelKey]bool{}
		for _, e := range s.Elements {
			b := rectImage(e.Bounds).Intersect(r)
			if e.Label == "" || e.Source != screen.SourceTree || b.Empty() || area(b) >= area(r)/2 {
				continue
			}
			c := e.Bounds.Center()
			if !image.Pt(c.X, c.Y).In(r) {
				continue
			}
			seen[labelKey{e.Label, c.X, c.Y}] = true
			if len(seen) >= 3 {
				return 3
			}
		}
		return len(seen)
	}
	if area(clip) >= area(full)/6 && count(clip) < 3 {
		return []image.Rectangle{clip}
	}
	var out []image.Rectangle
	var walk func(*uiNode)
	walk = func(n *uiNode) {
		a := n.Attrs
		if a["visible"] == "false" || (a["hostWindowId"] != "" && a["hostWindowId"] != focus) {
			return
		}
		r := rectImage(bounds(a["bounds"])).Intersect(clip)
		kind := strings.ToLower(a["type"])
		switch kind {
		case "web", "webview", "canvas", "surface", "xcomponent", "rendernode", "component3d":
			if !r.Empty() && area(r) >= area(full)/8 && count(r) < 3 {
				out = append(out, r)
				return // children are already covered by this region
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(root)
	// At most four recognizer calls; coalesce busy overlapping surfaces.
	if len(out) > 4 {
		r := out[0]
		for _, other := range out[1:] {
			r = r.Union(other)
		}
		out = []image.Rectangle{r.Intersect(clip)}
	}
	return out
}

func selectOCRRegions(s *screen.Screen, opt driver.ObserveOptions, areas []image.Rectangle) []image.Rectangle {
	if !opt.OCR || s.Locked || s.Width <= 0 || s.Height <= 0 {
		return nil
	}
	if opt.OCRAll {
		return []image.Rectangle{image.Rect(0, 0, s.Width, s.Height)}
	}
	return areas
}

func sameLayout(a, b *screen.Screen) bool {
	return a.App.ID == b.App.ID && a.Width == b.Width && a.Height == b.Height && reflect.DeepEqual(a.Elements, b.Elements)
}

// The screenshot is still captured once. Only the requested regions are
// recognized; normalized results are mapped back to native screen pixels.
func recognizeRegions(img image.Image, regions []image.Rectangle, recognize func(image.Image, ocr.Options) ([]ocr.Line, error)) ([]ocr.Line, error) {
	full := img.Bounds()
	var all []ocr.Line
	for _, r := range regions {
		r = r.Add(full.Min).Intersect(full)
		if r.Empty() {
			continue
		}
		pic := img
		if r != full {
			crop := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
			draw.Draw(crop, crop.Bounds(), img, r.Min, draw.Src)
			pic = crop
		}
		lines, err := recognize(pic, ocr.Options{Languages: ocr.Languages})
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			l.X = (float64(r.Min.X-full.Min.X) + l.X*float64(r.Dx())) / float64(full.Dx())
			l.Y = (float64(r.Min.Y-full.Min.Y) + l.Y*float64(r.Dy())) / float64(full.Dy())
			l.W *= float64(r.Dx()) / float64(full.Dx())
			l.H *= float64(r.Dy()) / float64(full.Dy())
			all = append(all, l)
		}
	}
	return all, nil
}
