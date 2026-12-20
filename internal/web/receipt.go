package web

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
)

const (
	// MaxReceiptBytes is the most a receipt photo may weigh; callers cap the body at this size.
	MaxReceiptBytes = 3 << 20
	maxReceiptSide  = 3200
	receiptSide     = 1600
	receiptQuality  = 82
)

// receiptSlot lets one receipt be redrawn at a time, since a large photo takes memory to decode.
var receiptSlot = make(chan struct{}, 1)

// redrawReceipt takes a JPEG or a PNG, told by its content, and draws it again as a JPEG whose longer side is
// at most receiptSide, never enlarged and never cropped. Transparency turns white and metadata is dropped.
// The size is read before the pixels, so a small file claiming a huge picture is refused unread.
func redrawReceipt(sent []byte) ([]byte, error) {
	if len(sent) > MaxReceiptBytes {
		return nil, errTooLarge
	}
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch {
	case bytes.HasPrefix(sent, []byte("\xff\xd8\xff")):
		config, decode = jpeg.DecodeConfig, jpeg.Decode
	case bytes.HasPrefix(sent, []byte("\x89PNG\r\n\x1a\n")):
		config, decode = png.DecodeConfig, png.Decode
	default:
		return nil, errNotPicture
	}
	size, err := config(bytes.NewReader(sent))
	switch {
	case err != nil || size.Width < 1 || size.Height < 1:
		return nil, errNotPicture
	case size.Width > maxReceiptSide || size.Height > maxReceiptSide:
		return nil, errTooLarge
	}

	receiptSlot <- struct{}{}
	defer func() { <-receiptSlot }()

	picture, err := decode(bytes.NewReader(sent))
	if err != nil {
		return nil, errNotPicture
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
