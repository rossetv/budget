package receipt

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color" //nolint:misspell // standard library package name
	"image/jpeg"
	"image/png"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The test pictures are flat tiles of tileSide pixels, so any pixel well inside a tile is known.
const tileSide = 64

func tile(x, y int) (luma, cb, cr uint8) {
	tx, ty := x/tileSide, y/tileSide
	return uint8(40 + (tx*13+ty*7)%160), uint8(100 + tx%8*7), uint8(100 + ty%8*7)
}

// jpegPicture writes a JPEG of flat blocks, which the standard library cannot make progressive, without
// colour subsampling or with four components. sampling holds each component's factors as the header does.
type jpegPicture struct {
	w, h        int
	progressive bool
	sampling    []byte
	app14       []byte // the colour transform byte of an Adobe marker, if any
	beforeFrame []byte
}

func (p jpegPicture) bytes() []byte {
	out := []byte{0xff, 0xd8}
	segment := func(marker byte, body ...byte) {
		out = append(out, 0xff, marker, byte((len(body)+2)>>8), byte(len(body)+2))
		out = append(out, body...)
	}
	if p.app14 != nil {
		segment(0xee, append([]byte("Adobe\x00\x64\x00\x00\x00\x00"), p.app14...)...)
	}
	segment(0xdb, append([]byte{0}, bytes.Repeat([]byte{1}, 64)...)...)
	out = append(out, p.beforeFrame...)
	n := len(p.sampling)
	frame := []byte{8, byte(p.h >> 8), byte(p.h), byte(p.w >> 8), byte(p.w), byte(n)}
	scan := []byte{byte(n)}
	for c, s := range p.sampling {
		frame = append(frame, byte(c+1), s, 0)
		scan = append(scan, byte(c+1), 0)
	}
	marker := byte(0xc0)
	if p.progressive {
		marker = 0xc2
	}
	segment(marker, frame...)
	// The DC table gives each of its twelve sizes a code of four bits; the AC table has the end of block alone.
	dc := append([]byte{0x00, 0, 0, 0, 12}, make([]byte, 12)...)
	segment(0xc4, append(dc, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)...)
	segment(0xc4, append([]byte{0x10, 1}, make([]byte, 16)...)...)
	if p.progressive {
		segment(0xda, append(scan, 0, 0, 0)...)
	} else {
		segment(0xda, append(scan, 0, 63, 0)...)
	}

	var acc, bits uint32
	put := func(value uint32, count int) {
		acc, bits = acc<<count|value&(1<<count-1), bits+uint32(count)
		for bits >= 8 {
			bits -= 8
			b := byte(acc >> bits)
			out = append(out, b)
			if b == 0xff {
				out = append(out, 0)
			}
		}
	}
	maxH, maxV := 1, 1
	for _, s := range p.sampling {
		maxH, maxV = max(maxH, int(s>>4)), max(maxV, int(s&15))
	}
	last := make([]int, n)
	for my := 0; my*8*maxV < p.h; my++ {
		for mx := 0; mx*8*maxH < p.w; mx++ {
			for c, s := range p.sampling {
				h, v := int(s>>4), int(s&15)
				for j := range h * v {
					x := (mx*h + j%h) * 8 * maxH / h
					y := (my*v + j/h) * 8 * maxV / v
					luma, cb, cr := tile(x, y)
					value := 8 * (int([]uint8{luma, cb, cr, 255}[c]) - 128)
					diff := value - last[c]
					last[c] = value
					size, raw := 0, diff
					for d := max(diff, -diff); d > 0; d >>= 1 {
						size++
					}
					if diff < 0 {
						raw--
					}
					put(uint32(size), 4)
					put(uint32(raw), size)
					if !p.progressive {
						put(0, 1)
					}
				}
			}
		}
	}
	put(0x7f, 7)
	return append(out, 0xff, 0xd9)
}

var (
	full420  = []byte{0x22, 0x11, 0x11}
	full444  = []byte{0x11, 0x11, 0x11}
	fourFull = []byte{0x11, 0x11, 0x11, 0x11}
)

func tiledPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r, g, b := color.YCbCrToRGB(tile(x, y)) //nolint:misspell // standard library function
			copy(img.Pix[y*img.Stride+x*4:], []byte{r, g, b, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// interlacedPNG is a whole, black, interlaced PNG of 16 bits a channel with transparency.
func interlacedPNG(w, h int) []byte {
	var data bytes.Buffer
	z := zlib.NewWriter(&data)
	for _, p := range [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}} {
		row := make([]byte, 1+8*((w-p[0]+p[2]-1)/p[2]))
		for range (h - p[1] + p[3] - 1) / p[3] {
			_, _ = z.Write(row)
		}
	}
	_ = z.Close()
	out := []byte("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, body []byte) {
		out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
		typed := append([]byte(kind), body...)
		out = binary.BigEndian.AppendUint32(append(out, typed...), crc32.ChecksumIEEE(typed))
	}
	header := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, uint32(w)), uint32(h))
	chunk("IHDR", append(header, 16, 6, 0, 0, 1))
	chunk("IDAT", data.Bytes())
	chunk("IEND", nil)
	return out
}

func ordinaryPictures() map[string]jpegPicture {
	return map[string]jpegPicture{
		"baseline 4:4:4":    {w: 3200, h: 3200, sampling: full444},
		"progressive 4:2:0": {w: 3200, h: 3200, sampling: full420, progressive: true},
		"progressive 4:4:4": {w: 3200, h: 2400, sampling: full444, progressive: true},
	}
}

func costlyPictures() map[string][]byte {
	// Bytes that the decoder passes over on the way to a marker.
	passedOver := []byte{0x00, 0x12, 0xff, 0x00, 0xff, 0xd3, 0xff}
	return map[string][]byte{
		"progressive CMYK": jpegPicture{w: 3200, h: 3200, sampling: fourFull, progressive: true, app14: []byte{0}}.bytes(),
		"progressive YCCK": jpegPicture{w: 3200, h: 3200, sampling: fourFull, progressive: true, app14: []byte{2}}.bytes(),
		"progressive 4:4:4": jpegPicture{w: 3200, h: 3200, sampling: full444, progressive: true,
			beforeFrame: passedOver}.bytes(),
		"progressive RGB": jpegPicture{w: 3200, h: 2400, sampling: full444, progressive: true, app14: []byte{0}}.bytes(),
		"interlaced PNG":  interlacedPNG(3200, 3200),
	}
}

// checkTiles compares the kept photo with the tiles it was made from, at the middle of every tile.
func checkTiles(t *testing.T, name string, kept []byte, w, h int) {
	t.Helper()
	got, err := jpeg.Decode(bytes.NewReader(kept))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	scale := max(w, h) / receiptSide
	if got.Bounds().Dx() != w/scale || got.Bounds().Dy() != h/scale {
		t.Fatalf("%s: got %v", name, got.Bounds())
	}
	for y := tileSide / 2; y < h; y += tileSide {
		for x := tileSide / 2; x < w; x += tileSide {
			wr, wg, wb := color.YCbCrToRGB(tile(x, y)) //nolint:misspell // standard library function
			r, g, b, _ := got.At(x/scale, y/scale).RGBA()
			for i, d := range []int{int(r>>8) - int(wr), int(g>>8) - int(wg), int(b>>8) - int(wb)} {
				if d < -6 || d > 6 {
					t.Fatalf("%s: channel %d at %d,%d is off by %d", name, i, x, y, d)
				}
			}
		}
	}
}

func TestOrdinaryPicturesAtFullSizeAreKept(t *testing.T) {
	for name, p := range ordinaryPictures() {
		kept, err := Redraw(p.bytes())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		checkTiles(t, name, kept, p.w, p.h)
	}
	kept, err := Redraw(tiledPNG(3200, 3200))
	if err != nil {
		t.Fatal(err)
	}
	checkTiles(t, "PNG", kept, 3200, 3200)
}

func TestPicturesThatTakeTooMuchMemoryToOpenAreRefused(t *testing.T) {
	for name, sent := range costlyPictures() {
		if _, err := Redraw(sent); !errors.Is(err, ErrTooCostly) {
			t.Errorf("%s: got %v, want ErrTooCostly", name, err)
		}
	}
}

func TestTheCostIsNoLessThanThePlanesTheDecoderHolds(t *testing.T) {
	// The first plane sampled less than the others.
	p := jpegPicture{w: 64, h: 64, sampling: []byte{0x11, 0x22, 0x22}}
	sent := p.bytes()
	got, err := jpeg.Decode(bytes.NewReader(sent))
	if err != nil {
		t.Fatal(err)
	}
	img := got.(*image.YCbCr)
	held := len(img.Y) + len(img.Cb) + len(img.Cr)
	if cost, ok := jpegCost(sent, p.w, p.h); !ok || cost < held {
		t.Errorf("counted %d bytes, the decoder holds %d", cost, held)
	}
}

func TestAColourMarkerAfterTheScanCountsAsOneBeforeIt(t *testing.T) {
	adobe := []byte("\xff\xee\x00\x0eAdobe\x00\x64\x00\x00\x00\x00\x00")
	// The last JFIF or plain APP0 marker decides, so this one takes back the JFIF one ahead of the frame.
	jfif := []byte("\xff\xe0\x00\x07JFIF\x00")
	plain := []byte("\xff\xe0\x00\x07JFXX\x00")
	p := jpegPicture{w: 3200, h: 2400, sampling: full444, progressive: true}
	withJFIF := p
	withJFIF.app14, withJFIF.beforeFrame = []byte{0}, jfif
	after := func(sent, marker []byte) []byte {
		return slices.Concat(sent[:len(sent)-2], marker, []byte{0xff, 0xd9})
	}
	before := p
	before.beforeFrame = adobe
	for name, sent := range map[string][]byte{
		"Adobe before": before.bytes(),
		"Adobe after":  after(p.bytes(), adobe),
		"APP0 after":   after(withJFIF.bytes(), plain),
	} {
		if _, err := Redraw(sent); !errors.Is(err, ErrTooCostly) {
			t.Errorf("%s: got %v, want ErrTooCostly", name, err)
		}
	}
}

func TestTheWaitForAPictureEndsWithTheContext(t *testing.T) {
	receiptSlot <- struct{}{}
	defer func() { <-receiptSlot }()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sent := tiledPNG(8, 8)
	if _, err := RedrawContext(ctx, sent); !errors.Is(err, context.Canceled) {
		t.Errorf("RedrawContext: got %v", err)
	}
	if _, err := CheckedContext(ctx, sent); !errors.Is(err, context.Canceled) {
		t.Errorf("CheckedContext: got %v", err)
	}
}

// CI runs this one alone in a small container.
func TestPicturesSentTogetherStayWithinMemory(t *testing.T) {
	var costly, ordinary [][]byte
	for _, sent := range costlyPictures() {
		costly = append(costly, sent)
	}
	for _, p := range ordinaryPictures() {
		ordinary = append(ordinary, p.bytes())
	}
	ordinary = append(ordinary, tiledPNG(3200, 3200))

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if _, err := Redraw(costly[i%len(costly)]); !errors.Is(err, ErrTooCostly) {
				t.Errorf("costly: got %v", err)
			}
		})
		wg.Go(func() {
			if _, err := Redraw(ordinary[i%len(ordinary)]); err != nil {
				t.Errorf("ordinary: %v", err)
			}
		})
	}
	wg.Wait()
	if _, err := Redraw(ordinary[0]); err != nil {
		t.Errorf("afterwards: %v", err)
	}
	// Only Linux has this file: the most the container has held.
	if peak, err := os.ReadFile("/sys/fs/cgroup/memory.peak"); err == nil {
		t.Logf("peak memory of the container, bytes: %s", strings.TrimSpace(string(peak)))
	}
}
