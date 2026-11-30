package pcmplay

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/Eyevinn/mp4ff/mp4"
	aac "github.com/tphakala/go-aac/pcm"
)

func TestM4AAACEditListAndSeek(t *testing.T) {
	const frames = 3*aacFrame + 511
	enc, err := aac.NewFrameEncoder(aac.Config{SampleRate: Rate, BitDepth: 16, Channels: 1})
	if err != nil {
		t.Fatal(err)
	}
	input := make([]byte, frames*2)
	for i := range frames {
		value := int16(12000 * math.Sin(2*math.Pi*600*float64(i)/Rate))
		binary.LittleEndian.PutUint16(input[i*2:], uint16(value))
	}
	var sizes []uint32
	var mdat mp4.MdatBox
	emit := func(au []byte, _ int) error {
		sizes = append(sizes, uint32(len(au)))
		mdat.Data = append(mdat.Data, au...)
		return nil
	}
	if err := enc.EncodeInterleaved(input, emit); err != nil {
		t.Fatal(err)
	}
	if err := enc.Flush(emit); err != nil {
		t.Fatal(err)
	}
	ftyp, movie := mp4.CreateFtyp(), mp4.NewMoovBox()
	mvhd := mp4.CreateMvhd()
	mvhd.Timescale, mvhd.Duration = Rate, frames
	movie.AddChild(mvhd)
	track := mp4.CreateEmptyTrak(1, Rate, "audio", "und")
	movie.AddChild(track)
	if err := track.SetAACDescriptorWithChannelConfig(2, 1, Rate); err != nil {
		t.Fatal(err)
	}
	edit := &mp4.EdtsBox{}
	edit.AddChild(&mp4.ElstBox{Entries: []mp4.ElstEntry{{SegmentDuration: frames, MediaTime: int64(enc.Delay()), MediaRateInteger: 1}}})
	track.AddChild(edit)
	track.Mdia.Mdhd.Duration = uint64(len(sizes) * aacFrame)
	table := track.Mdia.Minf.Stbl
	table.Stsz.SampleSize = sizes
	table.Stsz.SampleNumber = uint32(len(sizes))
	table.Stts.SampleCount, table.Stts.SampleTimeDelta = []uint32{uint32(len(sizes))}, []uint32{aacFrame}
	if err := table.Stsc.AddEntry(1, uint32(len(sizes)), 1); err != nil {
		t.Fatal(err)
	}
	table.Stco.ChunkOffset = []uint32{0}
	table.Stco.ChunkOffset[0] = uint32(ftyp.Size() + movie.Size() + 8)
	var data bytes.Buffer
	for _, box := range []mp4.Box{ftyp, movie, &mdat} {
		if err := box.Encode(&data); err != nil {
			t.Fatal(err)
		}
	}

	d, err := m4aDecoder(bytes.NewReader(data.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if d.channels != 1 || d.rate != Rate || d.frames != frames {
		t.Fatalf("AAC presentation: %d channels at %d Hz, %d frames", d.channels, d.rate, d.frames)
	}
	buf := make([]float32, frames)
	r := sampleReader{decoder: d}
	for i := range buf {
		s, err := r.next()
		if err != nil {
			t.Fatalf("sample %d: %v", i, err)
		}
		buf[i] = s[0]
	}
	if err := d.seek(2300); err != nil {
		t.Fatal(err)
	}
	after := sampleReader{decoder: d}
	for i := 2300; i < 2360; i++ {
		s, err := after.next()
		if err != nil || math.Abs(float64(s[0]-buf[i])) > .002 {
			t.Fatalf("seek sample %d: %g instead of %g, %v", i, s[0], buf[i], err)
		}
	}
	if err := d.seek(int64(len(sizes) * aacFrame)); err != nil {
		t.Fatal(err)
	}
	if n, err := d.read(make([]float32, 8)); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("past AAC data: %d, %v", n, err)
	}
}
