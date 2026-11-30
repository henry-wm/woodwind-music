package pcmplay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"sync/atomic"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

const (
	chunkFrames  = 2048
	bufferChunks = 18
)

// Track owns a decoder and a bounded queue of stereo PCM. Its consumer is
// the audio callback. The decoder does all I/O and conversion off that thread.
type Track struct {
	cancel              context.CancelFunc
	blocks              chan []float32
	ready, done, closed atomic.Bool
	total, hint         atomic.Int64
	failure             atomic.Pointer[error]
	position            time.Duration
	speed               float64

	chunk                         []float32
	read, lastFrame               int64
	publishedRead, publishedFrame atomic.Int64
	started                       atomic.Bool
	end, entered                  atomic.Int64
}

func Decode(stream music.Stream, at, duration time.Duration, speed float64) *Track {
	ctx, cancel := context.WithCancel(context.Background())
	t := &Track{cancel: cancel, blocks: make(chan []float32, bufferChunks), position: at, speed: speed}
	if duration > at {
		t.hint.Store(int64((duration - at).Seconds() * Rate / speed))
	}
	go t.decode(ctx, stream)
	return t
}

func (t *Track) Close() {
	t.closed.Store(true)
	t.cancel()
}
func (t *Track) Ready() bool       { return t.ready.Load() && !t.closed.Load() }
func (t *Track) HasRendered() bool { return t.started.Load() }
func (t *Track) EndFrame() int64   { return t.end.Load() }
func (t *Track) EnterFrame() int64 { return t.entered.Load() }
func (t *Track) Err() error {
	if err := t.failure.Load(); err != nil {
		return *err
	}
	return nil
}

func (t *Track) Duration() time.Duration {
	total := t.total.Load()
	if total == 0 {
		total = t.hint.Load()
	}
	if total == 0 {
		return 0
	}
	return t.position + time.Duration(float64(total)*t.speed/Rate*float64(time.Second))
}

func (t *Track) Position(heardFrame int64) time.Duration {
	read, frame := t.publishedRead.Load(), t.publishedFrame.Load()
	read = max(0, read-max(0, frame-heardFrame))
	pos := t.position + time.Duration(float64(read)*t.speed/Rate*float64(time.Second))
	if duration := t.Duration(); duration > 0 {
		pos = min(pos, duration)
	}
	return pos
}

func (t *Track) decode(ctx context.Context, stream music.Stream) {
	defer func() {
		if cause := recover(); cause != nil {
			err := fmt.Errorf("audio decoder failed: %v", cause)
			t.failure.Store(&err)
		}
		close(t.blocks)
		t.done.Store(true)
	}()
	err := t.decodeStream(ctx, stream)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.failure.Store(&err)
	}
}

func (t *Track) decodeStream(ctx context.Context, stream music.Stream) error {
	src, err := openSource(ctx, stream)
	if err != nil {
		return err
	}
	defer src.Close()
	d, err := openDecoder(src, stream.Type, t.position > 0)
	if err != nil {
		return err
	}
	if d.rate < 4000 || d.rate > 768000 || d.channels < 1 || d.channels > 2 {
		return errors.New("unsupported PCM sample layout")
	}
	start := int64(t.position.Seconds() * float64(d.rate))
	if d.frames > 0 {
		start = min(start, d.frames-1)
		t.total.Store(int64(math.Ceil(float64(d.frames-start) * Rate / (float64(d.rate) * t.speed))))
	}
	r := sampleReader{decoder: d}
	if start > 0 {
		if d.seek != nil {
			if err := d.seek(start); err != nil {
				return err
			}
		} else {
			for i := int64(0); i < start; i++ {
				if i%chunkFrames == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
				if _, err := r.next(); err != nil {
					return err
				}
			}
		}
	}
	err = t.convert(ctx, &r, max(0, d.frames-start))
	if err == nil && !t.Ready() {
		return errors.New("audio contained no samples")
	}
	return err
}

type stereo [2]float32

type sampleReader struct {
	decoder
	data          [8192]float32
	offset, count int
	err           error
}

func (r *sampleReader) next() (stereo, error) {
	if r.offset+r.channels > r.count {
		if r.err != nil {
			return stereo{}, r.err
		}
		r.count, r.err = r.read(r.data[:len(r.data)/r.channels*r.channels])
		r.offset = 0
		if r.count < r.channels {
			if r.err == nil {
				r.err = io.ErrNoProgress
			}
			return stereo{}, r.err
		}
	}
	i := r.offset
	r.offset += r.channels
	return stereo{r.data[i], r.data[i+r.channels-1]}, nil
}

func (t *Track) convert(ctx context.Context, r *sampleReader, inputFrames int64) error {
	a, err := r.next()
	if err != nil {
		return err
	}
	b, tail := r.next()
	step := float64(r.rate) * t.speed / Rate
	var sourceIndex, outputIndex int64
	var block []float32
	emit := func() bool {
		select {
		case t.blocks <- block:
			if len(t.blocks) >= 3 {
				t.ready.Store(true)
			}
			block = nil
			return true
		case <-ctx.Done():
			return false
		}
	}
	for {
		pos := float64(outputIndex) * step
		want := int64(pos)
		if inputFrames > 0 && want >= inputFrames {
			break
		}
		for sourceIndex < want && tail == nil {
			a = b
			b, tail = r.next()
			sourceIndex++
		}
		if sourceIndex < want {
			break
		}
		if tail != nil || inputFrames > 0 && sourceIndex+1 >= inputFrames {
			b = a
		}
		fraction := float32(pos - float64(want))
		if block == nil {
			block = make([]float32, 0, chunkFrames*2)
		}
		block = append(block, a[0]+(b[0]-a[0])*fraction, a[1]+(b[1]-a[1])*fraction)
		outputIndex++
		if len(block) == cap(block) && !emit() {
			return ctx.Err()
		}
	}
	if len(block) > 0 && !emit() {
		return ctx.Err()
	}
	t.total.Store(outputIndex)
	if outputIndex > 0 {
		t.ready.Store(true)
	}
	if tail != nil && !errors.Is(tail, io.EOF) && !errors.Is(tail, io.ErrUnexpectedEOF) {
		return tail
	}
	return nil
}

func (t *Track) available() bool {
	if len(t.chunk) == 0 {
		select {
		case t.chunk = <-t.blocks:
		default:
		}
	}
	return len(t.chunk) > 0
}

func (t *Track) take(frame int64) stereo {
	s := stereo{t.chunk[0], t.chunk[1]}
	t.chunk = t.chunk[2:]
	if t.read == 0 {
		t.started.Store(true)
	}
	t.read++
	t.lastFrame = frame
	return s
}

func (t *Track) publish() {
	t.publishedFrame.Store(t.lastFrame)
	t.publishedRead.Store(t.read)
}
