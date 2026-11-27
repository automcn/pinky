package harmony

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"
	"time"

	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/h264enc"
)

// Stream mirrors screenshots through Pinky's native H.264 encoder.
// No separate encoder command or recording app is needed.
func (d *Device) Stream(ctx context.Context, opt driver.StreamOptions) (driver.Stream, error) {
	if err := h264enc.Available(); err != nil {
		return nil, fmt.Errorf("harmony: live preview needs an H.264 encoder: %w", err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	first, err := d.capture(ctx)
	if err != nil {
		return nil, err
	}
	if d.cancel != nil {
		d.cancel()
	}
	sctx, cancel := context.WithCancel(ctx)
	fps := 2
	if opt.MaxFPS > 0 {
		fps = min(opt.MaxFPS, 2)
	}
	w, h := first.Bounds().Dx(), first.Bounds().Dy()
	blank := image.NewRGBA(image.Rect(0, 0, w, h))
	st, err := startPreviewStream(sctx, first, fps, func(frameCtx context.Context) image.Image {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.previewMu.Lock()
		if d.inputs > 0 || d.closed {
			d.previewMu.Unlock()
			return nil
		}
		captureCtx, captureCancel := context.WithCancel(frameCtx)
		d.previewCancel = captureCancel
		d.previewMu.Unlock()
		defer func() {
			captureCancel()
			d.previewMu.Lock()
			d.previewCancel = nil
			d.previewMu.Unlock()
		}()
		img, err := d.capturePreview(captureCtx, image.Pt(w, h))
		if captureCtx.Err() != nil {
			return nil // Input interrupted this optional frame.
		}
		if err != nil {
			if errors.Is(err, errDisplayChanged) {
				cancel()
				return nil
			}
			return blank
		}
		// Rotation requires a new stream with its new dimensions.
		if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
			cancel()
			return nil
		}
		return img
	})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("harmony: starting live preview: %v: %w", err, driver.ErrUnsupported)
	}
	d.cancel = cancel
	return st, nil
}

// previewStream encodes each fresh image immediately rather than waiting
// for another HDC capture to flush a subprocess pipe. The native encoder
// is shared with the iOS driver and the recorder.
type previewStream struct {
	w, h    int
	packets chan driver.Packet
	done    chan struct{}
	cancel  context.CancelFunc
	mu      sync.Mutex
	err     error
}

func startPreviewStream(ctx context.Context, first image.Image, fps int, next func(context.Context) image.Image) (*previewStream, error) {
	w, h := first.Bounds().Dx(), first.Bounds().Dy()
	if w <= 0 || h <= 0 || w%2 != 0 || h%2 != 0 || fps <= 0 {
		return nil, fmt.Errorf("harmony: invalid preview size or frame rate")
	}
	enc, err := h264enc.New(w, h, h264enc.Options{FPS: fps, BitRate: 2_500_000})
	if err != nil {
		return nil, err
	}
	sctx, cancel := context.WithCancel(ctx)
	s := &previewStream{w: w, h: h, packets: make(chan driver.Packet, 16), done: make(chan struct{}), cancel: cancel}
	go s.run(sctx, enc, first, fps, next)
	return s, nil
}

func (s *previewStream) run(ctx context.Context, enc *h264enc.Encoder, img image.Image, fps int, next func(context.Context) image.Image) {
	defer close(s.done)
	defer close(s.packets)
	defer enc.Close()
	start := time.Now()
	var lastKey time.Time
	send := func(p driver.Packet) bool {
		select {
		case s.packets <- p:
			return true
		case <-ctx.Done():
			return false
		}
	}
	for {
		if ctx.Err() != nil {
			return
		}
		if img != nil {
			y, uv, w, h := h264enc.ImageToNV12(img)
			if w != s.w || h != s.h {
				return
			}
			now := time.Now()
			key := lastKey.IsZero() || now.Sub(lastKey) >= 10*time.Second
			out, err := enc.Encode(y, uv, now.Sub(start), key)
			if err != nil {
				s.mu.Lock()
				s.err = err
				s.mu.Unlock()
				return
			}
			times := enc.PacketTimes()
			for i, e := range out {
				pts := now.Sub(start)
				if i < len(times) {
					pts = times[i]
				}
				if e.KeyFrame {
					lastKey = now
					if len(e.Config) > 0 && !send(driver.Packet{Data: e.Config, PTS: pts, Config: true}) {
						return
					}
				}
				if !send(driver.Packet{Data: e.Data, PTS: pts, KeyFrame: e.KeyFrame}) {
					return
				}
			}
		}
		timer := time.NewTimer(time.Second / time.Duration(fps))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		img = next(ctx)
	}
}

func (s *previewStream) Codec() driver.Codec           { return driver.H264 }
func (s *previewStream) Size() (int, int)              { return s.w, s.h }
func (s *previewStream) Packets() <-chan driver.Packet { return s.packets }
func (s *previewStream) Err() error                    { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
func (s *previewStream) Close() error                  { s.cancel(); <-s.done; return s.Err() }

var _ driver.Stream = (*previewStream)(nil)

func (d *Device) Checkup(ctx context.Context) (driver.Checkup, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cu := driver.Checkup{Family: "huawei", System: d.info.OSVersion}
	out, err := d.shell(ctx, "uitest", "--version")
	if err != nil {
		return cu, err
	}
	cu.Checks = append(cu.Checks, driver.Check{ID: "harmony_control", Status: driver.CheckPass, Detail: "UITest " + string(out) + "; tap, swipe, navigation and app launch are available. Appending text into a verified native rich-text editor is supported."})
	status, detail := driver.CheckPass, "Screenshots and the screenshot-based live mirror are available (up to 2 fps)."
	fix := ""
	if err := h264enc.Available(); err != nil {
		status = driver.CheckWarn
		fix = "h264_encoder"
		detail = "Screenshots are available; the host H.264 encoder is unavailable: " + err.Error()
	}
	if _, err := d.capture(ctx); err != nil {
		status, fix, detail = driver.CheckFail, driver.FixScreenshot, err.Error()
	}
	cu.Checks = append(cu.Checks, driver.Check{ID: driver.CheckScreen, Status: status, Fix: fix, Detail: detail})
	return cu, nil
}
