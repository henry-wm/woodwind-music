package pcmplay

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
	"github.com/mewkiz/flac"
	aac "github.com/tphakala/go-aac/pcm"

	"github.com/HengWh/woodwind-music/internal/music"
)

const Rate = 48000

type decoder struct {
	rate, channels int
	frames         int64
	read           func([]float32) (int, error)
	seek           func(int64) error
}

func Supported(stream music.Stream) bool {
	switch stream.Type {
	case "wav", "flac", "ogg", "mp3", "aac", "m4a":
		return true
	default:
		return false
	}
}

func openSource(ctx context.Context, stream music.Stream) (io.ReadSeekCloser, error) {
	if stream.OpenAudio != nil {
		return stream.OpenAudio(ctx)
	}
	if path, ok := music.PathOf(stream.URL); ok {
		return os.Open(path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stream.URL, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return nil, errors.New("unsupported PCM source")
	}
	for k, v := range stream.Headers {
		req.Header.Set(k, v)
	}
	return &httpAudio{req: req, client: music.HeadersStay(http.DefaultClient, req.URL.Hostname(), stream.Headers), size: stream.Size}, nil
}

// httpAudio keeps sequential reads on one request. A seek makes a new range
// request; downloads served by the offline store wait for the requested bytes.
type httpAudio struct {
	req    *http.Request
	client *http.Client
	body   io.ReadCloser
	offset int64
	size   int64
}

func (r *httpAudio) Read(p []byte) (int, error) {
	if r.body == nil {
		if r.size > 0 && r.offset >= r.size {
			return 0, io.EOF
		}
		req := r.req.Clone(r.req.Context())
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Del("Range")
		if r.offset != 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", r.offset))
		}
		res, err := r.client.Do(req)
		if err != nil {
			return 0, err
		}
		if res.StatusCode == http.StatusPartialContent {
			contentRange := res.Header.Get("Content-Range")
			if !strings.HasPrefix(contentRange, fmt.Sprintf("bytes %d-", r.offset)) {
				res.Body.Close()
				return 0, errors.New("invalid audio range")
			}
			if _, size, ok := strings.Cut(contentRange, "/"); ok {
				if total, err := strconv.ParseInt(size, 10, 64); err == nil && total > 0 {
					r.size = total
				}
			}
		} else if res.StatusCode != http.StatusOK || r.offset != 0 {
			res.Body.Close()
			return 0, fmt.Errorf("audio request: %s", res.Status)
		} else if res.ContentLength > 0 {
			r.size = res.ContentLength
		}
		r.body = res.Body
	}
	n, err := r.body.Read(p)
	r.offset += int64(n)
	return n, err
}

func (r *httpAudio) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += r.offset
	case io.SeekEnd:
		if r.size <= 0 {
			return 0, errors.New("audio size unavailable")
		}
		offset += r.size
	default:
		return 0, errors.New("invalid audio seek")
	}
	if offset < 0 {
		return 0, errors.New("negative audio offset")
	}
	if offset != r.offset {
		r.Close()
		r.offset = offset
	}
	return offset, nil
}

func (r *httpAudio) Close() error {
	if r.body == nil {
		return nil
	}
	err := r.body.Close()
	r.body = nil
	return err
}

func openDecoder(src io.ReadSeeker, format string, seek bool) (decoder, error) {
	switch format {
	case "wav":
		return wavDecoder(src)
	case "flac":
		return flacDecoder(src, seek)
	case "ogg":
		var input io.Reader = src
		if h, ok := src.(*httpAudio); ok && (!seek || h.size <= 0) {
			input = struct{ io.Reader }{src}
		}
		r, err := oggvorbis.NewReader(input)
		if err != nil {
			return decoder{}, err
		}
		d := decoder{rate: r.SampleRate(), channels: r.Channels(), frames: r.Length(), read: r.Read}
		if r.Length() > 0 {
			d.seek = r.SetPosition
		}
		return d, nil
	case "mp3":
		return mp3Decoder(src, seek)
	case "m4a":
		return m4aDecoder(src)
	case "aac":
		if err := skipID3(src); err != nil {
			return decoder{}, err
		}
		r, err := aac.NewDecoder(src)
		if err != nil {
			return decoder{}, err
		}
		info := r.Info()
		return decoder{rate: info.SampleRate, channels: info.Channels, read: int16Reader(r)}, nil
	default:
		return decoder{}, errors.New("unsupported PCM format")
	}
}

func int16Reader(r io.Reader) func([]float32) (int, error) {
	raw := make([]byte, 8192)
	return func(out []float32) (int, error) {
		n, err := io.ReadFull(r, raw[:min(len(raw), len(out)*2)])
		for i := range n / 2 {
			out[i] = float32(int16(binary.LittleEndian.Uint16(raw[i*2:]))) / 32768
		}
		return n / 2, err
	}
}

func flacDecoder(src io.ReadSeeker, seek bool) (decoder, error) {
	open := flac.New
	if seek {
		open = func(r io.Reader) (*flac.Stream, error) { return flac.NewSeek(src) }
	}
	r, err := open(src)
	if err != nil {
		return decoder{}, err
	}
	info := r.Info
	channels := int(info.NChannels)
	if channels < 1 || channels > 2 || info.BitsPerSample < 4 || info.BitsPerSample > 32 {
		return decoder{}, errors.New("unsupported FLAC format")
	}
	scale := float32(math.Ldexp(1, int(info.BitsPerSample)-1))
	var samples [][]int32
	var i, skip int
	read := func(out []float32) (int, error) {
		for len(samples) == 0 || i >= len(samples[0]) {
			f, err := r.ParseNext()
			if err != nil {
				return 0, err
			}
			if len(f.Subframes) != channels {
				return 0, errors.New("FLAC channel count changed")
			}
			samples = samples[:0]
			for _, s := range f.Subframes {
				samples = append(samples, s.Samples)
			}
			i, skip = skip, 0
		}
		n := min(len(out)/channels, len(samples[0])-i)
		for k := range n {
			for ch := range channels {
				out[k*channels+ch] = float32(samples[ch][i+k]) / scale
			}
		}
		i += n
		return n * channels, nil
	}
	d := decoder{rate: int(info.SampleRate), channels: channels, frames: int64(info.NSamples), read: read}
	if seek {
		d.seek = func(pos int64) error {
			base, err := r.Seek(uint64(pos))
			if err == nil {
				samples, skip = nil, int(pos-int64(base))
			}
			return err
		}
	}
	return d, nil
}

func skipID3(src io.ReadSeeker) error {
	var header [10]byte
	n, err := io.ReadFull(src, header[:])
	if n == 0 && err != nil {
		return err
	}
	offset := int64(0)
	if n == len(header) && string(header[:3]) == "ID3" {
		offset = 10 + int64(header[6]&127)<<21 + int64(header[7]&127)<<14 + int64(header[8]&127)<<7 + int64(header[9]&127)
		if header[3] == 4 && header[5]&16 != 0 {
			offset += 10
		}
	}
	_, err = src.Seek(offset, io.SeekStart)
	return err
}

func mp3Decoder(src io.ReadSeeker, seek bool) (decoder, error) {
	if err := skipID3(src); err != nil {
		return decoder{}, err
	}
	var first [256]byte
	n, _ := io.ReadFull(src, first[:])
	leading, frames := mp3Trim(first[:n])
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return decoder{}, err
	}
	var input io.Reader = struct{ io.Reader }{src}
	if _, streaming := src.(*httpAudio); seek && !streaming {
		input = src
	}
	r, err := mp3.NewDecoder(input)
	if err != nil {
		return decoder{}, err
	}
	if leading > 0 {
		if _, err := io.CopyN(io.Discard, r, leading*4); err != nil {
			return decoder{}, err
		}
	}
	if frames == 0 && r.Length() > 0 {
		frames = r.Length() / 4
	}
	d := decoder{rate: r.SampleRate(), channels: 2, frames: frames, read: int16Reader(r)}
	if r.Length() > 0 {
		d.seek = func(pos int64) error {
			_, err := r.Seek((leading+pos)*4, io.SeekStart)
			return err
		}
	}
	return d, nil
}

func mp3Trim(b []byte) (leading, frames int64) {
	if len(b) < 40 || b[0] != 0xff || b[1]&0xe0 != 0xe0 || b[1]&6 != 2 {
		return 0, 0
	}
	mpeg1 := b[1]&0x18 == 0x18
	mono := b[3]&0xc0 == 0xc0
	offset, perFrame := 4, int64(576)
	if mpeg1 {
		perFrame = 1152
		if mono {
			offset += 17
		} else {
			offset += 32
		}
	} else if mono {
		offset += 9
	} else {
		offset += 17
	}
	if len(b) < offset+12 || string(b[offset:offset+4]) != "Xing" && string(b[offset:offset+4]) != "Info" {
		return 0, 0
	}
	flags := binary.BigEndian.Uint32(b[offset+4:])
	if flags&1 == 0 {
		return 0, 0
	}
	count := int64(binary.BigEndian.Uint32(b[offset+8:]))
	offset += 12
	if flags&2 != 0 {
		offset += 4
	}
	if flags&4 != 0 {
		offset += 100
	}
	if flags&8 != 0 {
		offset += 4
	}
	// The metadata frame is decoded by go-mp3. LAME's delay excludes the
	// decoder's 529 samples of priming.
	if len(b) >= offset+24 {
		encoder := string(b[offset : offset+4])
		if encoder == "LAME" || encoder == "Lavf" || encoder == "Lavc" {
			delay := int64(b[offset+21])<<4 | int64(b[offset+22])>>4
			padding := int64(b[offset+22]&15)<<8 | int64(b[offset+23])
			if padding >= 529 && count*perFrame > delay+padding {
				return perFrame + delay + 529, count*perFrame - delay - padding
			}
		}
	}
	if count > 0 {
		return perFrame, count * perFrame
	}
	return 0, 0
}
