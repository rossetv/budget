package receipt

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color" //nolint:misspell // standard library package name
	"image/jpeg"
	"slices"
	"testing"
)

// exifOf is an APP1 segment whose first directory holds a camera's maker and the orientation.
func exifOf(order binary.AppendByteOrder, orientation uint16) []byte {
	tiff := []byte("II")
	if order == binary.BigEndian {
		tiff = []byte("MM")
	}
	tiff = order.AppendUint16(tiff, 42)
	tiff = order.AppendUint32(tiff, 8)
	tiff = order.AppendUint16(tiff, 2)
	for _, entry := range [][2]uint16{{0x010f, 0}, {0x0112, orientation}} {
		tiff = order.AppendUint16(tiff, entry[0])
		tiff = order.AppendUint16(tiff, 3) // a short
		tiff = order.AppendUint32(tiff, 1)
		tiff = order.AppendUint16(tiff, entry[1])
		tiff = append(tiff, 0, 0)
	}
	body := append([]byte("Exif\x00\x00"), tiff...)
	return append(binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(body)+2)), body...)
}

func withSegment(jpg, segment []byte) []byte { return slices.Concat(jpg[:2], segment, jpg[2:]) }

// quarters is a 64x48 JPEG: red top left, green top right, blue bottom left, white bottom right.
func quarters(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			c := color.RGBA{R: 255, A: 255} //nolint:misspell // standard library type
			switch {
			case y < 24 && x >= 32:
				c = color.RGBA{G: 255, A: 255} //nolint:misspell // standard library type
			case y >= 24 && x < 32:
				c = color.RGBA{B: 255, A: 255} //nolint:misspell // standard library type
			case y >= 24:
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255} //nolint:misspell // standard library type
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// corners names the colours near the four corners of a JPEG: top left, top right, bottom left, bottom right.
func corners(t *testing.T, jpg []byte) (string, image.Point) {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	size := img.Bounds().Size()
	var names []byte
	for _, at := range []image.Point{{4, 4}, {size.X - 5, 4}, {4, size.Y - 5}, {size.X - 5, size.Y - 5}} {
		r, g, _, _ := img.At(at.X, at.Y).RGBA()
		switch {
		case r > 0x8000 && g > 0x8000:
			names = append(names, 'W')
		case r > 0x8000:
			names = append(names, 'R')
		case g > 0x8000:
			names = append(names, 'G')
		default:
			names = append(names, 'B')
		}
	}
	return string(names), size
}

func TestAPhotoIsKeptUprightByItsOrientation(t *testing.T) {
	jpg := quarters(t)
	wide, tall := image.Pt(64, 48), image.Pt(48, 64)
	for i, want := range []struct {
		corners string
		size    image.Point
	}{
		{"RGBW", wide}, {"GRWB", wide}, {"WBGR", wide}, {"BWRG", wide},
		{"RBGW", tall}, {"BRWG", tall}, {"WGBR", tall}, {"GWRB", tall},
	} {
		orientation := uint16(i + 1)
		for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
			out, err := Redraw(withSegment(jpg, exifOf(order, orientation)))
			if err != nil {
				t.Fatal(err)
			}
			if got, size := corners(t, out); got != want.corners || size != want.size {
				t.Errorf("orientation %d, %v: %s at %v, want %s at %v", orientation, order, got, size, want.corners, want.size)
			}
		}
	}
}

// brokenExif are blocks that say nothing a picture can be turned by; each is a change to one that says 6.
func brokenExif() map[string][]byte {
	// From the start of the segment: the byte order is at 10, the directory's offset at 14, its count at 18,
	// and the orientation entry at 32.
	change := func(at int, to ...byte) []byte {
		b := exifOf(binary.BigEndian, 6)
		copy(b[at:], to)
		return b
	}
	cut := func(n int) []byte {
		b := exifOf(binary.BigEndian, 6)[:n]
		binary.BigEndian.PutUint16(b[2:], uint16(n-2))
		return b
	}
	return map[string][]byte{
		"not Exif":                     change(4, 'J'),
		"no byte order":                change(10, 'X', 'X'),
		"not 42":                       change(12, 0, 41),
		"a directory past the end":     change(14, 0xff, 0xff, 0xff, 0xff),
		"a directory inside the head":  change(14, 0, 0, 0, 2),
		"no entries":                   change(18, 0, 0),
		"no orientation in the block":  change(32, 0x01, 0x13),
		"of another type":              change(34, 0, 4),
		"more than one":                change(36, 0, 0, 0, 2),
		"0":                            change(40, 0, 0),
		"9":                            change(40, 0, 9),
		"cut in the head":              cut(14),
		"cut before the count":         cut(19),
		"cut in the entry":             cut(40),
		"a segment longer than it has": change(2, 0xff, 0xff),
		"a segment of no length":       change(2, 0, 0),
	}
}

func TestABrokenBlockLeavesThePictureAsItIs(t *testing.T) {
	jpg := quarters(t)
	for name, block := range brokenExif() {
		sent := withSegment(jpg, block)
		if got := orientation(sent); got != 1 {
			t.Errorf("%s: orientation %d", name, got)
		}
		// A length that lies is the decoder's to refuse; every other block is only passed over.
		if name == "a segment longer than it has" || name == "a segment of no length" {
			continue
		}
		if out, err := Redraw(sent); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got, _ := corners(t, out); got != "RGBW" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func FuzzOrientation(f *testing.F) {
	f.Add(withSegment([]byte{0xff, 0xd8, 0xff, 0xd9}, exifOf(binary.LittleEndian, 8)))
	for _, block := range brokenExif() {
		f.Add(withSegment([]byte{0xff, 0xd8, 0xff, 0xd9}, block))
	}
	f.Fuzz(func(t *testing.T, sent []byte) {
		if got := orientation(sent); got < 1 || got > 8 {
			t.Errorf("orientation %d from %x", got, sent)
		}
	})
}
