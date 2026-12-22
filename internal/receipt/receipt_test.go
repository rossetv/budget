package receipt

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color" //nolint:misspell // standard library package name
	"image/jpeg"
	"image/png"
	"os"
	"testing"
)

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func redrawnSize(t *testing.T, w, h int) image.Rectangle {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	out, err := Redraw(pngOf(t, img))
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("output is not a JPEG: %v", err)
	}
	return got.Bounds()
}

func TestReceiptTransparencyTurnsWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 10; x++ {
			img.Set(x, y, color.NRGBA{0, 0, 0, 255}) //nolint:misspell // standard library type
		}
	}
	out, err := Redraw(pngOf(t, img))
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := got.At(15, 10).RGBA(); r>>8 < 240 {
		t.Errorf("transparent pixel is not white: %d", r>>8)
	}
	if r, _, _, _ := got.At(3, 10).RGBA(); r>>8 > 40 {
		t.Errorf("opaque black pixel was lost: %d", r>>8)
	}
}

func TestReceiptLargePictureShrinksKeepingAspect(t *testing.T) {
	if got := redrawnSize(t, 2400, 1200); got.Dx() != 1600 || got.Dy() != 800 {
		t.Errorf("got %v, want 1600x800", got)
	}
}

func TestReceiptSmallPictureIsNotEnlarged(t *testing.T) {
	if got := redrawnSize(t, 800, 600); got.Dx() != 800 || got.Dy() != 600 {
		t.Errorf("got %v, want 800x600", got)
	}
}

func TestReceiptHugeClaimIsRefusedUnread(t *testing.T) {
	chunk := make([]byte, 13)
	binary.BigEndian.PutUint32(chunk[0:], 4000)
	binary.BigEndian.PutUint32(chunk[4:], 4000)
	chunk[8], chunk[9] = 8, 6
	head := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	head = append(head, chunk...)
	head = binary.BigEndian.AppendUint32(head, crc32.ChecksumIEEE(head[12:]))
	// No pixel data follows, so a full decode would fail as not a picture, not as too large.
	if _, err := Redraw(head); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v, want ErrTooLarge", err)
	}
}

// withScans returns a JPEG with extra minimal scan headers before its end marker.
func withScans(t *testing.T, extra int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	scan := []byte{0xff, 0xda, 0x00, 0x08, 0x01, 0x01, 0x00, 0x00, 0x3f, 0x00, 0x00}
	out := append([]byte{}, b[:len(b)-2]...)
	for range extra {
		out = append(out, scan...)
	}
	return append(out, 0xff, 0xd9)
}

// repeatFirstScan returns the progressive JPEG in testdata with its first scan (the DC scan) repeated extra
// more times. Each copy is a valid scan, so the decoder accepts the result: only the scan limit stops it.
func repeatFirstScan(t *testing.T, extra int) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/progressive.jpg")
	if err != nil {
		t.Fatal(err)
	}
	sos := []byte{0xff, 0xda}
	first := bytes.Index(b, sos)
	next := first + 2 + bytes.Index(b[first+2:], sos)
	out := append([]byte{}, b[:next]...)
	for range extra {
		out = append(out, b[first:next]...)
	}
	return append(out, b[next:]...)
}

func TestReceiptRefusesJPEGRepeatingScansWithoutDecoding(t *testing.T) {
	many := repeatFirstScan(t, 2*maxReceiptScans)
	if _, err := jpeg.Decode(bytes.NewReader(many)); err != nil {
		t.Fatalf("fixture must decode without the limit: %v", err)
	}
	if _, err := Redraw(many); !errors.Is(err, ErrNotPicture) {
		t.Errorf("got %v, want ErrNotPicture", err)
	}
	if _, err := Redraw(repeatFirstScan(t, 2)); err != nil {
		t.Errorf("a few repeated scans refused: %v", err)
	}
}

func TestReceiptCountsScansPastEntropyData(t *testing.T) {
	if got := countScans(withScans(t, 0)); got != 1 {
		t.Errorf("baseline: got %d scans, want 1", got)
	}
	if got := countScans(withScans(t, 9)); got != 10 {
		t.Errorf("progressive-like: got %d scans, want 10", got)
	}
	if _, err := Redraw(withScans(t, 0)); err != nil {
		t.Errorf("baseline JPEG refused: %v", err)
	}
}

func TestReceiptRefusesGarbageAndOversizeBody(t *testing.T) {
	if _, err := Redraw([]byte("not a picture")); !errors.Is(err, ErrNotPicture) {
		t.Errorf("garbage: got %v", err)
	}
	if _, err := Redraw([]byte("\xff\xd8\xff garbage")); !errors.Is(err, ErrNotPicture) {
		t.Errorf("bad jpeg: got %v", err)
	}
	if _, err := Redraw(make([]byte, MaxReceiptBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversize: got %v", err)
	}
}

const tinyPDF = "%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"

func TestAPDFIsAcceptedOnlyWithItsHeaderAndEndMarker(t *testing.T) {
	if err := CheckPDF([]byte(tinyPDF)); err != nil {
		t.Errorf("a PDF refused: %v", err)
	}
	long := tinyPDF + string(bytes.Repeat([]byte{' '}, 900))
	if err := CheckPDF([]byte(long)); err != nil {
		t.Errorf("a PDF with trailing padding refused: %v", err)
	}
	for name, b := range map[string]string{
		"no header":      "\n" + tinyPDF,
		"no end marker":  "%PDF-1.4\n1 0 obj<<>>endobj\n",
		"marker too far": tinyPDF + string(bytes.Repeat([]byte{' '}, 1100)),
		"a zip":          "PK\x03\x04word/document.xml%%EOF",
	} {
		if err := CheckPDF([]byte(b)); !errors.Is(err, ErrBadPDF) {
			t.Errorf("%s: got %v, want ErrBadPDF", name, err)
		}
	}
	big := append([]byte(tinyPDF), make([]byte, MaxReceiptBytes)...)
	big = append(big, "%%EOF"...)
	if err := CheckPDF(big); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversize: got %v", err)
	}
}

func TestKindIsToldFromTheFirstBytes(t *testing.T) {
	for want, b := range map[string]string{KindPhoto: "\xff\xd8\xff\xe0", KindPDF: tinyPDF, "": "PK\x03\x04"} {
		if got := Kind([]byte(b)); got != want {
			t.Errorf("Kind(%.6q) = %q, want %q", b, got, want)
		}
	}
}
