package web

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

const hidden = "GPS 53.0000N CANARY-7731"

// chunk is one PNG chunk with its checksum.
func chunk(kind string, data []byte) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, uint32(len(data)))
	out.WriteString(kind)
	out.Write(data)
	_ = binary.Write(&out, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), data...)))
	return out.Bytes()
}

// photo is a PNG with text and EXIF data hidden in it, after its header.
func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i)
	}
	var plain bytes.Buffer
	must(t, png.Encode(&plain, img))
	b := plain.Bytes()
	headerEnd := 8 + 4 + 4 + 13 + 4
	var out bytes.Buffer
	out.Write(b[:headerEnd])
	out.Write(chunk("tEXt", []byte("Comment\x00"+hidden)))
	out.Write(chunk("eXIf", []byte("MM\x00\x2a"+hidden)))
	out.Write(b[headerEnd:])
	return out.Bytes()
}

// bomb claims a huge picture in a file of a few bytes.
func bomb() []byte {
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:], 100_000)
	binary.BigEndian.PutUint32(header[4:], 100_000)
	header[8], header[9] = 8, 2 // 8 bits, RGB
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, chunk("IHDR", header)...)
	out = append(out, chunk("IDAT", []byte{0x78, 0x9c})...)
	return append(out, chunk("IEND", nil)...)
}

func (s *site) putPicture(t *testing.T, id int64, email, kind string, body []byte) *http.Request {
	t.Helper()
	r := request(t, "PUT", fmt.Sprintf("/api/people/%d/picture", id), email, string(body))
	r.Header.Set("Content-Type", kind)
	return r
}

func TestAPictureIsDrawnAnewWithoutWhatIsHiddenInIt(t *testing.T) {
	t.Parallel()
	s := household(t)
	// The header says PNG, but what counts is the content.
	if w := s.serve(s.putPicture(t, s.sam.ID, sam, "image/jpeg", photo(t, 300, 200))); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	w := s.do(t, "GET", fmt.Sprintf("/api/people/%d/picture", s.sam.ID), alex, "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("got %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	got := w.Body.Bytes()
	if bytes.Contains(got, []byte("CANARY")) || bytes.Contains(got, []byte("Exif")) {
		t.Error("the hidden data was kept")
	}
	size, err := jpeg.DecodeConfig(bytes.NewReader(got))
	if err != nil || size.Width != pictureSide || size.Height != pictureSide {
		t.Errorf("the picture is %+v, %v", size, err)
	}
}

func TestPicturesThatCannotBeUsedAreRefused(t *testing.T) {
	t.Parallel()
	var tooBig bytes.Buffer
	must(t, jpeg.Encode(&tooBig, image.NewGray(image.Rect(0, 0, 1100, 10)), nil))
	for _, c := range []struct {
		name, kind string
		body       []byte
		status     int
		code       model.ProblemCode
	}{
		{"a text file", "image/png", []byte("not a picture at all"), 415, model.ProblemNotPicture},
		{"a GIF", "image/gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), 415, model.ProblemNotPicture},
		{"a broken PNG", "image/png", photo(t, 20, 20)[:60], 415, model.ProblemNotPicture},
		{"a huge picture in a small file", "image/png", bomb(), 413, model.ProblemTooLarge},
		{"over 1024 pixels a side", "image/jpeg", tooBig.Bytes(), 413, model.ProblemTooLarge},
		{"over 1 MB", "image/jpeg", append([]byte("\xff\xd8\xff"), make([]byte, maxPictureBytes)...), 413, model.ProblemTooLarge},
		{"sent as a form", "text/plain", photo(t, 20, 20), 415, model.ProblemNotPicture},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := household(t)
			wantProblem(t, s.serve(s.putPicture(t, s.sam.ID, sam, c.kind, c.body)), c.status, c.code)
			if _, err := s.store.Picture(t.Context(), s.sam.ID); err == nil {
				t.Error("a picture was saved")
			}
		})
	}
}

func TestOnlyTheAdminChangesAnotherPersonsPicture(t *testing.T) {
	t.Parallel()
	s := household(t)
	wantProblem(t, s.serve(s.putPicture(t, s.alex.ID, sam, "image/png", photo(t, 20, 20))), http.StatusForbidden, model.ProblemForbidden)
	if w := s.serve(s.putPicture(t, s.sam.ID, alex, "image/png", photo(t, 20, 20))); w.Code != http.StatusNoContent {
		t.Fatalf("the admin got %d", w.Code)
	}
	if w := s.do(t, "DELETE", fmt.Sprintf("/api/people/%d/picture", s.sam.ID), sam, ""); w.Code != http.StatusNoContent {
		t.Fatalf("removing their own got %d", w.Code)
	}
	if _, err := s.store.Picture(t.Context(), s.sam.ID); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("the picture is still there: %v", err)
	}
}
