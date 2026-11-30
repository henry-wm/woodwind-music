package pcmplay

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/Eyevinn/mp4ff/mp4"
	"github.com/dhowden/tag"
	aac "github.com/tphakala/go-aac/pcm"
)

const aacFrame = 1024

func mp4Movie(src io.ReadSeeker) (*mp4.MoovBox, error) {
	var offset uint64
	for range 128 {
		h, err := mp4.DecodeHeader(src)
		if err != nil {
			return nil, err
		}
		if h.Size < uint64(h.Hdrlen) || h.Size > math.MaxInt64-offset {
			return nil, errors.New("invalid M4A box size")
		}
		if h.Name == "moov" {
			const maxMovieMetadata = 16 << 20
			if h.Size > maxMovieMetadata {
				return nil, errors.New("M4A sample metadata exceeds the playback limit")
			}
			box, err := mp4.DecodeBoxBody(offset, h, io.LimitReader(src, int64(h.Size)-int64(h.Hdrlen)))
			if err != nil {
				return nil, err
			}
			return box.(*mp4.MoovBox), nil
		}
		offset += h.Size
		if _, err := src.Seek(int64(offset), io.SeekStart); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("M4A movie metadata not found")
}

func m4aDecoder(src io.ReadSeeker) (decoder, error) {
	movie, err := mp4Movie(src)
	if err != nil {
		return decoder{}, err
	}
	for _, track := range movie.Traks {
		m := track.Mdia
		if m == nil || m.Hdlr == nil || m.Hdlr.HandlerType != "soun" || m.Minf == nil || m.Mdhd == nil {
			continue
		}
		table := m.Minf.Stbl
		if table == nil || table.Stsd == nil || table.Stsd.Mp4a == nil || table.Stts == nil ||
			table.Stsz == nil || table.Stsc == nil || table.Stco == nil && table.Co64 == nil || track.GetNrSamples() == 0 {
			continue
		}
		if len(table.Stsd.Children) != 1 || track.CheckDataIsSelfContained() != nil {
			continue
		}
		entry := table.Stsd.Mp4a
		desc := entry.Esds
		if desc == nil && entry.Wave != nil {
			desc = entry.Wave.Esds
		}
		if desc == nil || desc.DecConfigDescriptor == nil || desc.DecConfigDescriptor.DecSpecificInfo == nil {
			continue
		}
		asc := desc.DecConfigDescriptor.DecSpecificInfo.DecConfig
		raw, err := aac.NewRawDecoder(asc)
		if err != nil {
			return decoder{}, err
		}
		channels, rate := raw.Channels(), raw.SampleRate()
		start, length, err := m4aTrim(src, movie, track, rate)
		if err != nil {
			return decoder{}, err
		}
		r := &aacSamples{src: src, table: table, lastUnit: track.GetNrSamples(), channels: channels, asc: asc}
		if err := r.seek(start); err != nil {
			return decoder{}, err
		}
		return decoder{rate: rate, channels: channels, frames: length, read: r.read,
			seek: func(frame int64) error { return r.seek(start + frame) }}, nil
	}
	return decoder{}, errors.New("M4A PCM playback requires a progressive AAC-LC audio track")
}

func m4aTrim(src io.ReadSeeker, movie *mp4.MoovBox, track *mp4.TrakBox, rate int) (int64, int64, error) {
	total := int64(track.GetNrSamples()) * aacFrame
	toSamples := func(ticks uint64, scale uint32) int64 {
		if scale == 0 {
			return 0
		}
		return int64(math.Round(float64(ticks) * float64(rate) / float64(scale)))
	}
	if track.Edts != nil && len(track.Edts.Elst) != 0 && movie.Mvhd != nil {
		entries := track.Edts.Elst[0].Entries
		if len(entries) != 1 || entries[0].MediaTime < 0 || entries[0].MediaRateFixed32() != 65536 {
			return 0, 0, errors.New("unsupported M4A audio edits")
		}
		e := entries[0]
		start := toSamples(uint64(e.MediaTime), track.Mdia.Mdhd.Timescale)
		length := toSamples(e.SegmentDuration, movie.Mvhd.Timescale)
		if start < 0 || start >= total || length <= 0 {
			return 0, 0, errors.New("invalid M4A audio edit")
		}
		return start, min(length, total-start), nil
	}
	if _, err := src.Seek(0, io.SeekStart); err == nil {
		if meta, err := tag.ReadFrom(src); err == nil {
			for k, v := range meta.Raw() {
				if !strings.EqualFold(k, "iTunSMPB") {
					continue
				}
				value, _ := v.(string)
				fields := strings.Fields(value)
				if len(fields) >= 4 {
					delay, de := strconv.ParseInt(fields[1], 16, 64)
					length, le := strconv.ParseInt(fields[3], 16, 64)
					if de == nil && le == nil && delay >= 0 && delay < total && length > 0 && length <= total-delay {
						return delay, length, nil
					}
				}
			}
		}
	}
	if duration := toSamples(track.Mdia.Mdhd.Duration, track.Mdia.Mdhd.Timescale); duration > 0 {
		total = min(total, duration)
	}
	return 0, total, nil
}

type aacSamples struct {
	src                      io.ReadSeeker
	table                    *mp4.StblBox
	lastUnit, unit, chunkEnd uint32
	channels                 int
	asc                      []byte
	sizeBuf, decoded         []byte
	skip                     int64
	raw                      *aac.FrameDecoder
}

func (r *aacSamples) seek(frame int64) error {
	// AAC overlapping windows require a preceding access unit after seeking.
	unit := uint32(max(0, frame/aacFrame-1)) + 1
	r.unit, r.chunkEnd = unit, 0
	r.skip = frame - int64(unit-1)*aacFrame
	r.decoded = r.decoded[:0]
	raw, err := aac.NewRawDecoder(r.asc)
	r.raw = raw
	return err
}

func (r *aacSamples) refill() error {
	if r.unit == 0 || r.unit > r.lastUnit {
		return io.EOF
	}
	if r.unit > r.chunkEnd {
		chunkNumber, _, err := r.table.Stsc.ChunkNrFromSampleNr(int(r.unit))
		if err != nil {
			return err
		}
		chunk, err := r.table.Stsc.GetChunk(uint32(chunkNumber))
		if err != nil {
			return err
		}
		var offset uint64
		if r.table.Stco != nil {
			offset, err = r.table.Stco.GetOffset(chunkNumber)
		} else {
			offset, err = r.table.Co64.GetOffset(chunkNumber)
		}
		if err != nil {
			return err
		}
		skip, err := r.table.Stsz.GetTotalSampleSize(chunk.StartSampleNr, r.unit-1)
		if err != nil || offset > math.MaxInt64 || skip > math.MaxInt64-offset {
			return errors.New("invalid M4A chunk offset")
		}
		if _, err := r.src.Seek(int64(offset+skip), io.SeekStart); err != nil {
			return err
		}
		r.chunkEnd = chunk.StartSampleNr + chunk.NrSamples - 1
	}
	n := int(r.table.Stsz.GetSampleSize(int(r.unit)))
	if n < 1 || n > 65535 {
		return errors.New("invalid AAC access unit size")
	}
	if cap(r.sizeBuf) < n {
		r.sizeBuf = make([]byte, n)
	}
	if _, err := io.ReadFull(r.src, r.sizeBuf[:n]); err != nil {
		return err
	}
	r.unit++
	out, _, err := r.raw.DecodeFrame(r.decoded[:0], r.sizeBuf[:n])
	r.decoded = out
	return err
}

func (r *aacSamples) read(out []float32) (int, error) {
	for len(r.decoded) == 0 {
		if err := r.refill(); err != nil {
			return 0, err
		}
		if r.skip > 0 {
			n := min(int64(len(r.decoded)/(r.channels*2)), r.skip)
			r.decoded = r.decoded[n*int64(r.channels)*2:]
			r.skip -= n
		}
	}
	count := min(len(out), len(r.decoded)/2)
	for i := range count {
		out[i] = float32(int16(binary.LittleEndian.Uint16(r.decoded[i*2:]))) / 32768
	}
	r.decoded = r.decoded[count*2:]
	return count, nil
}
