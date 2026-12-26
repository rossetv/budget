package receipt

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color" //nolint:misspell // standard library package name
)

// maxDecodeBytes is the most memory decoding one picture may hold.
const maxDecodeBytes = 120 << 20

// decodeCost works out from the header of a JPEG or a PNG what the standard decoder will hold to open it.
// The sides must already be within MaxReceiptSide. It reports false where the header cannot be read.
func decodeCost(sent []byte, size image.Config) (int, bool) {
	if sent[0] == 0xff {
		return jpegCost(sent, size.Width, size.Height)
	}
	return pngCost(sent, size)
}

// pngCost counts the decoded picture, and for an interlaced one the pass images beside it.
func pngCost(b []byte, size image.Config) (int, bool) {
	perPixel := 4 // the most an 8-bit picture can take, transparency included
	//nolint:misspell // standard library type
	if _, ok := size.ColorModel.(color.Palette); ok {
		perPixel = 1
	}
	switch size.ColorModel {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model: //nolint:misspell // standard library package name
		perPixel = 8
	}
	// The decoder skips unknown chunks, even ahead of IHDR, so it is looked for.
	for i := 8; i+8 <= len(b); {
		length := int(binary.BigEndian.Uint32(b[i:]))
		if string(b[i+4:i+8]) == "IHDR" {
			if i+8+13 > len(b) {
				break
			}
			if b[i+8+12] != 0 {
				perPixel *= 2
			}
			return size.Width * size.Height * perPixel, true
		}
		if length > len(b) {
			break
		}
		i += 12 + length
	}
	return 0, false
}

// jpegCost walks the marker segments up to the first scan the same way jpeg.Decode does, so that both see the
// same frame header. Of what follows it looks only for the markers that bear on the cost.
func jpegCost(b []byte, width, height int) (int, bool) {
	var frame []byte
	var progressive, jfif, adobeUntransformed bool
	for i := 2; ; {
		for i+1 < len(b) && b[i] != 0xff {
			i++
		}
		if i+1 >= len(b) {
			return 0, false
		}
		m := b[i+1]
		i += 2
		if m == 0 {
			continue
		}
		for m == 0xff && i < len(b) {
			m = b[i]
			i++
		}
		if m >= 0xd0 && m <= 0xd7 {
			continue
		}
		if m == 0xd9 || i+2 > len(b) {
			return 0, false
		}
		n := int(binary.BigEndian.Uint16(b[i:])) - 2
		i += 2
		if n < 0 || n > len(b)-i {
			return 0, false
		}
		segment := b[i : i+n]
		i += n
		switch {
		case m == 0xda:
			// The decoder reads markers to the end of the file, and a JFIF or Adobe one there can make it take
			// the second copy, so that is counted wherever either may follow.
			late := bytes.Contains(b[i:], []byte{0xff, 0xe0}) || bytes.Contains(b[i:], []byte{0xff, 0xee})
			return frameCost(frame, width, height, progressive, !jfif, adobeUntransformed, late)
		case m >= 0xc0 && m <= 0xc2:
			frame, progressive = segment, m == 0xc2
		case m == 0xe0 && n >= 5:
			jfif = string(segment[:5]) == "JFIF\x00"
		case m == 0xee && n >= 12 && string(segment[:5]) == "Adobe":
			adobeUntransformed = segment[11] == 0
		}
	}
}

// frameCost adds up what the frame header asks for: a plane for each component by its sampling, four bytes for
// each coefficient a progressive picture keeps between scans, and the second copy a CMYK or RGB picture needs.
func frameCost(frame []byte, width, height int, progressive, notJFIF, adobeUntransformed, late bool) (int, bool) {
	n := (len(frame) - 6) / 3
	if (n != 1 && n != 3 && n != 4) || len(frame) != 6+3*n {
		return 0, false
	}
	var h, v [4]int
	maxH, maxV := 1, 1
	for c := range n {
		h[c], v[c] = int(frame[7+3*c]>>4), int(frame[7+3*c]&0x0f)
		for _, f := range []int{h[c], v[c]} {
			if f != 1 && f != 2 && f != 4 {
				return 0, false
			}
		}
		if n == 1 {
			h[c], v[c] = 1, 1
		}
		maxH, maxV = max(maxH, h[c]), max(maxV, v[c])
	}
	// The pixels of one sampling unit, with the picture padded to whole blocks of them.
	unit := 64 * ((width + 8*maxH - 1) / (8 * maxH)) * ((height + 8*maxV - 1) / (8 * maxV))

	coefficients := 0
	for c := range n {
		coefficients += unit * h[c] * v[c]
	}
	planes := coefficients
	if n > 1 {
		// Where the sampling is not a usual one, the decoder gives both colour planes the full size.
		usual := h[1] == h[2] && v[1] == v[2] && h[0] == maxH && v[0] == maxV &&
			maxV/v[1] <= 2
		if !usual {
			planes = unit * (h[0]*v[0] + 2*maxH*maxV)
			if n == 4 {
				planes += unit * h[3] * v[3]
			}
		}
	}
	cost := planes
	if progressive {
		cost += 4 * coefficients
	}
	rgb := n == 3 && (late || notJFIF && (adobeUntransformed || (frame[6] == 'R' && frame[9] == 'G' && frame[12] == 'B')))
	if n == 4 || rgb {
		cost += 4 * width * height
	}
	return cost, true
}
