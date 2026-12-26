package receipt

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"runtime/debug"
)

// The ways a receipt is refused, each a reason a person can read.
var (
	ErrTooLarge   = errors.New("the receipt is too large")
	ErrNotPicture = errors.New("the receipt is not a picture or a PDF")
	ErrBadPDF     = errors.New("the PDF is damaged")
	ErrTooCostly  = errors.New("the picture takes too much memory to open")
)

// The kinds of receipt, told by the first bytes of what is stored.
const (
	KindPhoto = "photo"
	KindPDF   = "pdf"
)

const (
	// MaxReceiptBytes is the most a receipt, photo or PDF, may weigh; callers cap the body at this size.
	MaxReceiptBytes = 3 << 20
	// MaxReceiptSide is the most pixels a photo may have on either side.
	MaxReceiptSide = 3200
	receiptSide    = 1600
	receiptQuality = 82
	// maxReceiptScans is far above the ten or so scans of a real progressive JPEG.
	maxReceiptScans = 100
)

// receiptSlot lets one receipt be redrawn at a time, since a large photo takes memory to decode.
var receiptSlot = make(chan struct{}, 1)

// Redraw takes a JPEG or a PNG, told by its content, and draws it again as a JPEG whose longer side is
// at most receiptSide, never enlarged and never cropped. A JPEG comes out the way up its EXIF orientation says.
// Transparency turns white and metadata is dropped.
// The header is read before the pixels, so a picture claiming too many of them, or one that would take too
// much memory to open, is refused unread.
func Redraw(sent []byte) ([]byte, error) {
	return RedrawContext(context.Background(), sent)
}

// RedrawContext is Redraw, giving up with the context's error if it ends while another picture is being drawn.
func RedrawContext(ctx context.Context, sent []byte) ([]byte, error) {
	if len(sent) > MaxReceiptBytes {
		return nil, ErrTooLarge
	}
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch {
	case bytes.HasPrefix(sent, []byte("\xff\xd8\xff")):
		config, decode = jpeg.DecodeConfig, jpeg.Decode
	case bytes.HasPrefix(sent, []byte("\x89PNG\r\n\x1a\n")):
		config, decode = png.DecodeConfig, png.Decode
	default:
		return nil, ErrNotPicture
	}
	size, err := config(bytes.NewReader(sent))
	switch {
	case err != nil || size.Width < 1 || size.Height < 1:
		return nil, ErrNotPicture
	case size.Width > MaxReceiptSide || size.Height > MaxReceiptSide:
		return nil, ErrTooLarge
	}

	if bytes.HasPrefix(sent, []byte("\xff\xd8")) && countScans(sent) > maxReceiptScans {
		return nil, ErrNotPicture
	}

	cost, ok := decodeCost(sent, size)
	switch {
	case !ok:
		return nil, ErrNotPicture
	case cost > maxDecodeBytes:
		return nil, ErrTooCostly
	}

	select {
	case receiptSlot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-receiptSlot }()
	// What earlier pictures left behind must be gone first, or two of them add up past the memory there is.
	debug.FreeOSMemory()

	picture, err := decode(bytes.NewReader(sent))
	if err != nil {
		return nil, ErrNotPicture
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, shrink(picture, receiptSide, orientation(sent)), &jpeg.Options{Quality: receiptQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// orientation reads which way up a JPEG is to be shown from its EXIF block: 1 to 8, and 1, as it is stored,
// where there is no block or it cannot be read.
func orientation(b []byte) int {
	if !bytes.HasPrefix(b, []byte("\xff\xd8")) {
		return 1
	}
	for i := 2; i+3 < len(b); {
		m := b[i+1]
		switch {
		case b[i] != 0xff || m == 0xff:
			i++
		case m == 0x00 || m == 0x01 || (m >= 0xd0 && m <= 0xd8):
			i += 2
		case m == 0xd9 || m == 0xda:
			return 1
		default:
			n := int(binary.BigEndian.Uint16(b[i+2:]))
			if n < 2 || n > len(b)-i-2 {
				return 1
			}
			if tiff, ok := bytes.CutPrefix(b[i+4:i+2+n], []byte("Exif\x00\x00")); ok && m == 0xe1 {
				return tiffOrientation(tiff)
			}
			i += 2 + n
		}
	}
	return 1
}

// tiffOrientation looks for the orientation in the first directory of an EXIF block, and nowhere else.
func tiffOrientation(t []byte) int {
	var order binary.ByteOrder = binary.LittleEndian
	switch {
	case bytes.HasPrefix(t, []byte("II*\x00")):
	case bytes.HasPrefix(t, []byte("MM\x00*")):
		order = binary.BigEndian
	default:
		return 1
	}
	if len(t) < 8 {
		return 1
	}
	at := uint64(order.Uint32(t[4:]))
	if at < 8 || at+2 > uint64(len(t)) {
		return 1
	}
	entries := t[at+2:]
	for range order.Uint16(t[at:]) {
		if len(entries) < 12 {
			return 1
		}
		if order.Uint16(entries) == 0x0112 {
			value := int(order.Uint16(entries[8:]))
			if order.Uint16(entries[2:]) != 3 || order.Uint32(entries[4:]) != 1 || value < 1 || value > 8 {
				return 1
			}
			return value
		}
		entries = entries[12:]
	}
	return 1
}

// upright says where the pixel at x, y of a picture w by h goes when it is turned or mirrored to be shown as
// its orientation says. From 5 on, width and height change places.
func upright(orientation, x, y, w, h int) (int, int) {
	switch orientation {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return h - 1 - y, x
	case 7:
		return h - 1 - y, w - 1 - x
	case 8:
		return y, w - 1 - x
	}
	return x, y
}

// countScans counts the scan headers of a JPEG by walking its marker segments. The decoder walks every block
// again for each scan, so a small file repeating one scan keeps it busy for minutes; the count is what is
// checked before decoding. A truncated file just ends the walk early.
func countScans(b []byte) int {
	scans := 0
	for i := 2; i+3 < len(b); {
		if b[i] != 0xff {
			i++
			continue
		}
		m := b[i+1]
		switch {
		case m == 0xff:
			i++
		case m == 0x00 || m == 0x01 || (m >= 0xd0 && m <= 0xd8):
			i += 2
		case m == 0xd9:
			return scans
		default:
			if m == 0xda {
				scans++
			}
			i += 2 + int(b[i+2])<<8 + int(b[i+3])
		}
	}
	return scans
}

// shrink draws src on white until its longer side is at most limit, each new pixel the average of the pixels
// it covers; a smaller picture keeps its size. Each pixel is put straight where the orientation has it. It draws
// a few rows at a time, so no full-size copy is made, nor a second small one to turn.
func shrink(src image.Image, limit, orientation int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	nw, nh := w, h
	if max(w, h) > limit {
		nw, nh = max(1, w*limit/max(w, h)), max(1, h*limit/max(w, h))
	}
	size := image.Rect(0, 0, nw, nh)
	if orientation >= 5 {
		size = image.Rect(0, 0, nh, nw)
	}
	dst := image.NewRGBA(size)
	rows := image.NewRGBA(image.Rect(0, 0, w, h/nh+1))
	span := func(i, from, to int) (int, int) {
		first, last := i*from/to, (i+1)*from/to
		return first, max(last, first+1)
	}
	for y := range nh {
		y0, y1 := span(y, h, nh)
		band := image.Rect(0, 0, w, y1-y0)
		draw.Draw(rows, band, image.White, image.Point{}, draw.Src)
		draw.Draw(rows, band, src, image.Pt(b.Min.X, b.Min.Y+y0), draw.Over)
		for x := range nw {
			x0, x1 := span(x, w, nw)
			var sum [4]int
			for sy := range y1 - y0 {
				row := rows.Pix[sy*rows.Stride+x0*4 : sy*rows.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					sum[0] += int(row[i])
					sum[1] += int(row[i+1])
					sum[2] += int(row[i+2])
					sum[3] += int(row[i+3])
				}
			}
			n := (y1 - y0) * (x1 - x0)
			at := dst.PixOffset(upright(orientation, x, y, nw, nh))
			for c := range sum {
				dst.Pix[at+c] = uint8(sum[c] / n)
			}
		}
	}
	return dst
}

// Kind tells what stored receipt bytes are from their first bytes: KindPhoto, KindPDF, or "" when unknown.
func Kind(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\xff\xd8")):
		return KindPhoto
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return KindPDF
	}
	return ""
}

// Checked gives the bytes to keep of a file whose kind its own bytes tell: a photo redrawn, a PDF as sent.
func Checked(sent []byte) ([]byte, error) {
	return CheckedContext(context.Background(), sent)
}

// CheckedContext is Checked, with RedrawContext's way of giving up the wait.
func CheckedContext(ctx context.Context, sent []byte) ([]byte, error) {
	if Kind(sent) == KindPDF {
		return sent, CheckPDF(sent)
	}
	return RedrawContext(ctx, sent)
}

// CheckPDF accepts a PDF that starts with its header and ends with its end marker within the last kilobyte,
// and weighs at most MaxReceiptBytes. It is stored as sent, so the check is the only gate.
func CheckPDF(sent []byte) error {
	if len(sent) > MaxReceiptBytes {
		return ErrTooLarge
	}
	tail := sent[max(0, len(sent)-1024):]
	if !bytes.HasPrefix(sent, []byte("%PDF-")) || !bytes.Contains(tail, []byte("%%EOF")) {
		return ErrBadPDF
	}
	return nil
}
