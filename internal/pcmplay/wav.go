package pcmplay

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

func wavDecoder(r io.ReadSeeker) (decoder, error) {
	var header [12]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return decoder{}, err
	}
	if string(header[:4]) != "RIFF" || string(header[8:]) != "WAVE" {
		return decoder{}, errors.New("unsupported WAV container")
	}
	var encoding, channels, rate, stride, bits int
	for {
		var chunk [8]byte
		if _, err := io.ReadFull(r, chunk[:]); err != nil {
			return decoder{}, err
		}
		size := int64(binary.LittleEndian.Uint32(chunk[4:]))
		start, err := r.Seek(0, io.SeekCurrent)
		if err != nil {
			return decoder{}, err
		}
		switch string(chunk[:4]) {
		case "fmt ":
			var format [40]byte
			if size < 16 {
				return decoder{}, errors.New("short WAV format")
			}
			if _, err := io.ReadFull(r, format[:min(size, int64(len(format)))]); err != nil {
				return decoder{}, err
			}
			encoding = int(binary.LittleEndian.Uint16(format[:]))
			if encoding == 0xfffe && size >= 40 {
				encoding = int(binary.LittleEndian.Uint16(format[24:]))
			}
			channels = int(binary.LittleEndian.Uint16(format[2:]))
			rate = int(binary.LittleEndian.Uint32(format[4:]))
			stride = int(binary.LittleEndian.Uint16(format[12:]))
			bits = int(binary.LittleEndian.Uint16(format[14:]))
		case "data":
			width := bits / 8
			if size == 0 || rate <= 0 || channels < 1 || channels > 2 || stride != width*channels ||
				!(encoding == 1 && (bits == 8 || bits == 16 || bits == 24 || bits == 32) || encoding == 3 && bits == 32) {
				return decoder{}, errors.New("unsupported WAV format")
			}
			raw := make([]byte, 4096*stride)
			d := decoder{rate: rate, channels: channels, frames: size / int64(stride)}
			d.seek = func(frame int64) error {
				_, err := r.Seek(start+frame*int64(stride), io.SeekStart)
				return err
			}
			d.read = func(out []float32) (int, error) {
				length := min(len(raw), len(out)/channels*stride)
				n, err := io.ReadFull(r, raw[:length])
				samples := n / stride * channels
				for i := range samples {
					b := raw[i*width:]
					switch {
					case encoding == 3:
						out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b))
					case bits == 8:
						out[i] = float32(int(b[0])-128) / 128
					case bits == 16:
						out[i] = float32(int16(binary.LittleEndian.Uint16(b))) / 32768
					case bits == 24:
						out[i] = float32(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)) / (1 << 31)
					default:
						out[i] = float32(int32(binary.LittleEndian.Uint32(b))) / (1 << 31)
					}
				}
				return samples, err
			}
			return d, nil
		}
		if _, err := r.Seek(start+size+(size&1), io.SeekStart); err != nil {
			return decoder{}, err
		}
	}
}
