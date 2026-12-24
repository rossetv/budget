package receipt

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
)

// The ways a receipt is refused, each a reason a person can read.
var (
	ErrTooLarge   = errors.New("the receipt is too large")
	ErrNotPicture = errors.New("the receipt is not a picture or a PDF")
	ErrBadPDF     = errors.New("the PDF is damaged")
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
// at most receiptSide, never enlarged and never cropped. Transparency turns white and metadata is dropped.
// The size is read before the pixels, so a small file claiming a huge picture is refused unread.
func Redraw(sent []byte) ([]byte, error) {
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

	receiptSlot <- struct{}{}
	defer func() { <-receiptSlot }()

	picture, err := decode(bytes.NewReader(sent))
	if err != nil {
		return nil, ErrNotPicture
	}
	b := picture.Bounds()
	flat := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), picture, b.Min, draw.Over)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, fitWithin(flat, receiptSide), &jpeg.Options{Quality: receiptQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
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

// fitWithin shrinks src, each new pixel the average of the pixels it covers, until its longer side is at most
// limit; a smaller picture is returned as it is.
func fitWithin(src *image.RGBA, limit int) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if max(w, h) <= limit {
		return src
	}
	nw, nh := max(1, w*limit/max(w, h)), max(1, h*limit/max(w, h))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	span := func(i, from, to int) (int, int) {
		first, last := i*from/to, (i+1)*from/to
		return first, max(last, first+1)
	}
	for y := range nh {
		y0, y1 := span(y, h, nh)
		for x := range nw {
			x0, x1 := span(x, w, nw)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					sum[0] += int(row[i])
					sum[1] += int(row[i+1])
					sum[2] += int(row[i+2])
					sum[3] += int(row[i+3])
				}
			}
			n := (y1 - y0) * (x1 - x0)
			at := y*dst.Stride + x*4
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
	if Kind(sent) == KindPDF {
		return sent, CheckPDF(sent)
	}
	return Redraw(sent)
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
