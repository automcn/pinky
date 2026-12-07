package harmony

import (
	"context"
	"encoding/json"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/ocr"
	"github.com/DIYgod/pinky/internal/screen"
)

func fixtureLayout(rich, web bool) []byte {
	main := uiNode{Attrs: map[string]string{"hostWindowId": "7", "bundleName": "com.test.fixture", "bounds": "[0,0][1000,2000]", "type": "Column"}}
	if rich {
		for _, row := range [][2]string{{"First", "[20,20][200,80]"}, {"Second", "[20,100][200,160]"}, {"Third", "[20,180][200,240]"}} {
			main.Children = append(main.Children, uiNode{Attrs: map[string]string{"type": "Text", "text": row[0], "bounds": row[1]}})
		}
	}
	main.Children = append(main.Children, uiNode{Attrs: map[string]string{"type": "Button", "clickable": "true", "bounds": "[900,20][990,100]"}})
	if web {
		main.Children = append(main.Children, uiNode{Attrs: map[string]string{"type": "Web", "bounds": "[100,400][900,1600]"}})
	}
	root := uiNode{Attrs: map[string]string{"bounds": "[0,0][1000,2000]"}, Children: []uiNode{main}}
	b, _ := json.Marshal(root)
	return b
}

func TestOCRSelection(t *testing.T) {
	for _, c := range []struct {
		name      string
		rich, web bool
		want      []image.Rectangle
	}{
		{"rich with unnamed icon", true, false, nil},
		{"sparse window", false, false, []image.Rectangle{image.Rect(0, 0, 1000, 2000)}},
		{"rich with sparse web region", true, true, []image.Rectangle{image.Rect(100, 400, 900, 1600)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var areas []image.Rectangle
			s, err := parseLayoutWithAreas(fixtureLayout(c.rich, c.web), "7", &areas)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(areas, c.want) {
				t.Fatalf("areas = %v, want %v", areas, c.want)
			}
			if got := selectOCRRegions(s, driver.ObserveOptions{}, areas); len(got) != 0 {
				t.Fatal("OCR off captured pixels")
			}
			if got := selectOCRRegions(s, driver.ObserveOptions{OCR: true}, areas); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("auto=%v", got)
			}
			if got := selectOCRRegions(s, driver.ObserveOptions{OCR: true, OCRAll: true}, areas); !reflect.DeepEqual(got, []image.Rectangle{image.Rect(0, 0, 1000, 2000)}) {
				t.Fatalf("all=%v", got)
			}
			s.Locked = true
			if got := selectOCRRegions(s, driver.ObserveOptions{OCR: true, OCRAll: true}, areas); len(got) != 0 {
				t.Fatal("locked OCR")
			}
		})
	}
}

func TestObserveStructuredReadUsesThreeCommands(t *testing.T) {
	for _, c := range []struct {
		name string
		rich bool
		opt  driver.ObserveOptions
	}{
		{"OCR explicitly off on sparse UI", false, driver.ObserveOptions{}},
		{"auto on rich UI with unnamed icon", true, driver.ObserveOptions{OCR: true}},
		{"policy forbids full OCR", false, driver.ObserveOptions{OCR: true, OCRAll: true, MayCapture: func(*screen.Screen) bool { return false }}},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := fixtureLayout(c.rich, false)
			calls := 0
			d := &Device{labels: map[string]string{"com.test.fixture": "Fixture"}, run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
				calls++
				cmd := args[len(args)-1]
				switch {
				case strings.Contains(cmd, "'dumpLayout'"):
					if !strings.Contains(cmd, "'trap'") || !strings.Contains(cmd, "'cat'") || !strings.Contains(cmd, "'rm'") {
						t.Fatal("layout not batched with cleanup")
					}
					return append([]byte("saved to /tmp/fixture\n__PINKY_LAYOUT__\n"), raw...), nil
				case strings.Contains(cmd, "'ScreenlockService'") && strings.Contains(cmd, "'WindowManagerService'"):
					return []byte(unlockedState + "calculator 0 100 7 1 1 0 10 0\nFocus window: 7\n"), nil
				default:
					t.Fatalf("unexpected command or screenshot: %s", cmd)
					return nil, nil
				}
			}}
			s, err := d.Observe(context.Background(), c.opt)
			if err != nil || s == nil || s.App.ID != "com.test.fixture" {
				t.Fatalf("observe = %+v, %v", s, err)
			}
			if calls != 3 {
				t.Fatalf("commands = %d, want 3", calls)
			}
		})
	}
}

func TestOCRRegionCoordinates(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1000, 2000))
	out, err := recognizeRegions(img, []image.Rectangle{image.Rect(100, 400, 900, 1600)}, func(im image.Image, _ ocr.Options) ([]ocr.Line, error) {
		if im.Bounds() != image.Rect(0, 0, 800, 1200) {
			t.Fatalf("crop = %v", im.Bounds())
		}
		return []ocr.Line{{Text: "synthetic", Confidence: 1, X: .5, Y: .25, W: .1, H: .1}}, nil
	})
	if err != nil || len(out) != 1 {
		t.Fatalf("out=%v, %v", out, err)
	}
	l := out[0]
	for _, v := range [][2]float64{{l.X, .5}, {l.Y, .35}, {l.W, .08}, {l.H, .06}} {
		if math.Abs(v[0]-v[1]) > 1e-9 {
			t.Fatalf("mapped line=%+v", l)
		}
	}
}

func TestRichEditorIsStructuredInput(t *testing.T) {
	raw := fixtureLayout(true, false)
	var root uiNode
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	root.Children[0].Children = append(root.Children[0].Children, uiNode{Attrs: map[string]string{"type": "RichEditor", "text": "synthetic", "focused": "true", "bounds": "[20,1500][800,1600]"}})
	raw, _ = json.Marshal(root)
	s, err := parseLayout(raw, "7")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Elements {
		if e.Label == "synthetic" && e.Role == screen.RoleInput {
			return
		}
	}
	t.Fatal("native rich editor not normalized as input")
}
