package harmony

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/DIYgod/pinky/internal/h264enc"
)

func TestNativePreviewEmitsFirstFrameBeforeNextCapture(t *testing.T) {
	if err := h264enc.Available(); err != nil {
		t.Skipf("host encoder: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entered := make(chan struct{})
	st, err := startPreviewStream(ctx, image.NewRGBA(image.Rect(0, 0, 64, 128)), 2, func(ctx context.Context) image.Image {
		close(entered)
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	gotConfig := false
	for {
		select {
		case p, ok := <-st.Packets():
			if !ok {
				t.Fatalf("preview ended: %v", st.Err())
			}
			if p.Config {
				gotConfig = true
			}
			if !p.Config && p.KeyFrame && len(p.Data) > 0 {
				if !gotConfig {
					t.Fatal("key frame has no preceding configuration")
				}
				select {
				case <-entered:
				case <-ctx.Done():
					t.Fatal("next capture did not start")
				}
				if err := st.Close(); err != nil {
					t.Fatal(err)
				}
				return
			}
		case <-ctx.Done():
			t.Fatal("first frame waited for next capture")
		}
	}
}
