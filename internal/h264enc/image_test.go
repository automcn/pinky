package h264enc

import "testing"

// TestToNV12RoundTrip checks the property that makes the scaling safe to
// apply to every picture rather than to one: a decoder that reads NV12 the
// standard way gets back the sample the JPEG carried, for every value from
// black to white. No picture is brightened or darkened by the conversion, so
// none is treated specially.
func TestToNV12RoundTrip(t *testing.T) {
	for v := 0; v < 256; v++ {
		if got := (int(fullToVideoY[v]) - 16) * 255 / 219; got < v-2 || got > v+2 {
			t.Fatalf("luma %d came back as %d", v, got)
		}
		c := fullToVideoC[v]
		if c < 16 || c > 240 {
			t.Fatalf("chroma %d outside video range: %d", v, c)
		}
		if got := 128 + (int(c)-128)*255/224; got < v-2 || got > v+2 {
			t.Fatalf("chroma %d came back as %d", v, got)
		}
	}
}
