package ios

import (
	"context"
	"fmt"
	"hash/fnv"
	"image"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/h264enc"
)

// The paths below iOS 27 get the phone's picture as separate frames (JPEG
// from WebDriverAgent's MJPEG server, or screenshots) and encode them to
// H.264 for the mirror and the recorder, which take only H.264 and HEVC.

// frame is one picture from a frameSource. key identifies its encoded
// bytes, so a picture that did not change is not decoded or encoded again.
// turn puts the picture the right way up. tagged says the picture itself
// says which way it is turned (an MJPEG frame's EXIF orientation tag).
// size, when set, reads the picture's size as encoded, before the turn,
// without decoding it.
type frame struct {
	key    uint64
	decode func() (image.Image, error)
	turn   quarter
	tagged bool
	size   func() (int, int, error)
}

// wide reports whether the frame, turned the right way up, is wider than
// it is tall; ok is false when its size is unknown, or when the frame does
// not say which way it is turned (untagged, an MJPEG frame may be the
// panel as it is or upright).
func (f frame) wide() (wide, ok bool) {
	if f.size == nil || !f.tagged {
		return false, false
	}
	w, h, err := f.size()
	if err != nil || w <= 0 || h <= 0 || w == h {
		return false, false
	}
	w, h = turnSize(w, h, f.turn)
	return w > h, true
}

// frameSource yields the phone's picture, one frame at a time.
type frameSource interface {
	next(ctx context.Context) (frame, error)
	Close() error
}

// Stream settings for the paths below iOS 27.
const (
	frameFPS     = 15
	frameBitRate = 2_500_000
	// frameRefresh is how often an unchanged picture is sent again as a key
	// frame, so a viewer that joins late gets a picture without waiting
	// for the screen to change. The phone's own stream on iOS 27 sends
	// nothing while still too.
	frameRefresh = 10 * time.Second
)

// frameStream is a driver.Stream of H.264 encoded from a frameSource.
type frameStream struct {
	src    frameSource
	log    *slog.Logger // what the stream says; discard when there is none
	cancel context.CancelFunc
	pk     chan driver.Packet
	done   chan struct{}
	w, h   int
	turn   atomic.Int32 // the last frame's turn, plus one; 0 before the first

	mu  sync.Mutex
	err error
}

// startFrameStream opens a source and starts encoding, without a logger.
// It returns once the first frame is encoded, so Size is known.
func startFrameStream(ctx context.Context, open func(context.Context) (frameSource, error), screenW, screenH int) (driver.Stream, error) {
	return startFrameStreamLog(ctx, nil, open, screenW, screenH)
}

// startFrameStreamLog is startFrameStream with a logger for what the stream
// does (nil: none). It returns once the first frame is encoded, so Size is
// known.
func startFrameStreamLog(ctx context.Context, log *slog.Logger, open func(context.Context) (frameSource, error), screenW, screenH int) (driver.Stream, error) {
	if err := h264enc.Available(); err != nil {
		return nil, fmt.Errorf("the live picture of iPhones below iOS 27 needs an H.264 encoder: %w", err)
	}
	sctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	src, err := open(sctx)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("video: %w", err)
	}
	s := &frameStream{src: src, log: logTo(log), cancel: cancel, pk: make(chan driver.Packet, 64), done: make(chan struct{})}
	first := make(chan error, 1)
	go s.run(sctx, first)
	select {
	case err := <-first:
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("video: %w", err)
		}
		return s, nil
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	}
}

func (s *frameStream) run(ctx context.Context, first chan<- error) {
	defer close(s.done)
	defer close(s.pk)
	var (
		enc     *h264enc.Encoder
		lastKey uint64
		lastAt  time.Time
		start   = time.Now()
		started bool
	)
	defer func() {
		if enc != nil {
			enc.Close()
		}
	}()
	fail := func(err error) {
		s.mu.Lock()
		if s.err == nil {
			s.err = err
		}
		s.mu.Unlock()
		if !started {
			first <- err
		}
	}
	for {
		f, err := s.src.next(ctx)
		if err != nil {
			if ctx.Err() != nil {
				err = nil
			}
			fail(err)
			return
		}
		now := time.Now()
		refresh := started && now.Sub(lastAt) >= frameRefresh
		if started && f.key == lastKey && !refresh {
			continue
		}
		img, err := f.decode()
		if err != nil {
			continue // a damaged frame; the next one will do
		}
		y, uv, w, h := toNV12(img)
		if w == 0 {
			continue
		}
		y, uv, w, h = turnNV12(y, uv, w, h, f.turn)
		s.turn.Store(int32(f.turn) + 1)
		if enc != nil {
			if ew, eh := enc.Size(); ew != w || eh != h {
				enc.Close() // the picture changed size (rotation)
				enc = nil
			}
		}
		forceKey := refresh
		if enc == nil {
			if enc, err = h264enc.New(w, h, h264enc.Options{FPS: frameFPS, BitRate: frameBitRate}); err != nil {
				fail(err)
				return
			}
			// Say which encoder the live picture runs on: a user who drops
			// a different FFmpeg next to Pinky.exe can see whether Media
			// Foundation's encoder took, and what it was asked for. The
			// encoder opens once per stream (and again when the picture
			// changes size), so this is one line per stream, not per
			// picture.
			s.log.Info("iphone: encoding the live picture", "encoder", enc.Name(),
				"size", fmt.Sprintf("%dx%d", w, h), "fps", frameFPS, "bitrate", frameBitRate)
			forceKey = true
			s.mu.Lock()
			s.w, s.h = w, h
			s.mu.Unlock()
		}
		out, err := enc.Encode(y, uv, now.Sub(start), forceKey)
		if err != nil {
			fail(err)
			return
		}
		// What the encoder gave back may be pictures from before the one
		// just fed: stamp each packet with the time its own picture was
		// taken, so that a viewer shows the picture as old as it is instead
		// of treating it as fresh when the encoder finishes with it.
		taken := enc.PacketTimes()
		lastKey, lastAt = f.key, now
		for i, e := range out {
			pts := now.Sub(start)
			if i < len(taken) {
				pts = taken[i]
			}
			if e.KeyFrame && len(e.Config) > 0 {
				if !s.send(ctx, driver.Packet{Data: e.Config, PTS: pts, Config: true}) {
					return
				}
			}
			if !s.send(ctx, driver.Packet{Data: e.Data, PTS: pts, KeyFrame: e.KeyFrame}) {
				return
			}
			if !started && e.KeyFrame {
				started = true
				first <- nil
			}
		}
	}
}

func (s *frameStream) send(ctx context.Context, p driver.Packet) bool {
	select {
	case s.pk <- p:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *frameStream) Codec() driver.Codec { return driver.H264 }

// lastTurn is the turn that put the last frame upright; ok is false before
// the first frame.
func (s *frameStream) lastTurn() (q quarter, ok bool) {
	n := s.turn.Load()
	return quarter(n - 1), n > 0
}

func (s *frameStream) Size() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w, s.h
}

func (s *frameStream) Packets() <-chan driver.Packet { return s.pk }

func (s *frameStream) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *frameStream) Close() error {
	s.cancel()
	err := s.src.Close()
	<-s.done
	return err
}

// toNV12 shares the video-range conversion with the other screenshot drivers.
func toNV12(img image.Image) ([]byte, []byte, int, int) {
	return h264enc.ImageToNV12(img)
}

// frameKey hashes a frame's encoded bytes.
func frameKey(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	return h.Sum64()
}
