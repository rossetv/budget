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
	maxPictureBytes = 1 << 20
	maxPictureSide  = 1024
	pictureSide     = 512
	pictureQuality  = 85
)

// redraw takes a JPEG or a PNG, told by its content, and draws its middle square anew as a JPEG of a fixed
// size. Nothing of the file but its pixels is kept, so where a photo was taken is lost. The size is read
// before the pixels, so that a small file claiming a huge picture is refused unread.
func redraw(sent []byte) ([]byte, error) {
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
	case size.Width > maxPictureSide || size.Height > maxPictureSide:
		return nil, errTooLarge
	}
	picture, err := decode(bytes.NewReader(sent))
	if err != nil {
		return nil, errNotPicture
	}

	b := picture.Bounds()
	side := min(b.Dx(), b.Dy())
	square := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(square, square.Bounds(), image.White, image.Point{}, draw.Src)
	from := image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2)
	draw.Draw(square, square.Bounds(), picture, from, draw.Over)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, resize(square, pictureSide), &jpeg.Options{Quality: pictureQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// resize gives each new pixel the average of the pixels it covers, or the nearest one when it grows.
func resize(src *image.RGBA, side int) *image.RGBA {
	from := src.Bounds().Dx()
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	span := func(i int) (int, int) {
		first, last := i*from/side, (i+1)*from/side
		return first, max(last, first+1)
	}
	for y := range side {
		y0, y1 := span(y)
		for x := range side {
			x0, x1 := span(x)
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
