package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/jpeg"
	"maps"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
)

type noteAnswer struct {
	Before struct {
		Untrusted struct{ Note string } `json:"untrusted"`
	} `json:"before"`
	After struct {
		Untrusted struct{ Note string } `json:"untrusted"`
	} `json:"after"`
}

// keep puts a receipt on a purchase as the store holds it, and gives its id.
func (h *home) keep(id string, data []byte, name string) int64 {
	h.t.Helper()
	r, _, err := h.store.AddReceipt(h.t.Context(), id, model.NewReceipt{Image: data, Sent: data, Name: name})
	h.must(err)
	return r.ID
}

// held is what the store has on a purchase, by name, oldest first.
func (h *home) held(id string) []string {
	h.t.Helper()
	list, err := h.store.ListReceipts(h.t.Context(), id)
	h.must(err)
	names := []string{}
	for _, r := range list {
		names = append(names, r.Name)
	}
	return names
}

// shown is a get_purchase answer's parts beyond the sentence and the JSON.
func (h *home) shown(cs *sdk.ClientSession, args map[string]any) []sdk.Content {
	h.t.Helper()
	res, err := cs.CallTool(h.t.Context(), &sdk.CallToolParams{Name: "get_purchase", Arguments: args})
	h.must(err)
	if res.IsError || len(res.Content) < 2 {
		h.t.Fatalf("get_purchase: error %v, %d parts", res.IsError, len(res.Content))
	}
	return res.Content[2:]
}

// pdfOf is a PDF of about n bytes that passes the check.
func pdfOf(n int) []byte {
	head, tail := []byte("%PDF-1.4\n"), []byte("\n%%EOF\n")
	return append(append(head, bytes.Repeat([]byte("x"), max(0, n-len(head)-len(tail)))...), tail...)
}

func bigPhoto(t *testing.T) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 2400, 1200))
	for x := range 2400 {
		img.Pix[5*img.Stride+x] = 200
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestANoteIsSetShownBeforeAndAfterAndClearedWithAnEmptyOne(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	var set noteAnswer
	call(t, alex, "set_purchase_note", map[string]any{"purchase_id": id, "note": "  for the party\n "}, &set)
	if set.Before.Untrusted.Note != "" || set.After.Untrusted.Note != "for the party" {
		t.Fatalf("setting: %+v", set)
	}
	var cleared noteAnswer
	call(t, alex, "set_purchase_note", map[string]any{"purchase_id": id, "note": ""}, &cleared)
	if cleared.Before.Untrusted.Note != "for the party" || cleared.After.Untrusted.Note != "" {
		t.Fatalf("clearing: %+v", cleared)
	}
}

func TestANoteOverTheLimitOrOnAPurchaseOutOfReachIsRefusedAndChangesNothing(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id, old := h.idOf("Corner Grocer"), h.idOf("Winter Market")
	var r refusal
	_, failed := call(t, h.claude(h.alex.Email), "set_purchase_note", map[string]any{"purchase_id": id, "note": strings.Repeat("a", model.MaxNote+1)}, &r)
	if !failed || r.Error.Code != model.ProblemBadRequest {
		t.Errorf("too long: %v %+v", failed, r)
	}
	_, failed = call(t, h.claude(h.sam.Email), "set_purchase_note", map[string]any{"purchase_id": old, "note": "hello"}, &r)
	if !failed || (r.Error.Code != model.ProblemNotFound && r.Error.Code != model.ProblemOutOfReach) {
		t.Errorf("out of reach: %v %+v", failed, r)
	}
	var got noteAnswer
	call(t, h.claude(h.alex.Email), "set_purchase_note", map[string]any{"purchase_id": old, "note": ""}, &got)
	if got.Before.Untrusted.Note != "" {
		t.Errorf("the refused note was stored: %q", got.Before.Untrusted.Note)
	}
}

func TestAPhotoReceiptIsRedrawnBeforeItIsKept(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	sent := bigPhoto(t)
	var out receiptAttached
	call(t, h.claude(h.alex.Email), "attach_receipt", map[string]any{"purchase_id": id, "content": b64(sent), "kind": "photo"}, &out)
	if out.Kind != "photo" || out.Untrusted.Name != "Photo" || out.Receipts != 1 {
		t.Fatalf("answer: %+v", out)
	}
	_, stored, err := h.store.GetReceipt(t.Context(), id, out.ReceiptID)
	h.must(err)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(stored))
	h.must(err)
	if bytes.Equal(stored, sent) || cfg.Width > 1600 {
		t.Errorf("kept as sent or not shrunk: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestASidewaysPhotoIsAttachedUprightAndOneAlreadyKeptSidewaysIsNotAddedAgain(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude(h.alex.Email)
	var b bytes.Buffer
	h.must(jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 64, 48)), nil))
	// EXIF orientation 6: to be shown 48x64.
	exif := "\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	sent := slices.Concat(b.Bytes()[:2], []byte(exif), b.Bytes()[2:])

	id := h.idOf("Corner Grocer")
	var out receiptAttached
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(sent), "kind": "photo"}, &out)
	_, stored, err := h.store.GetReceipt(t.Context(), id, out.ReceiptID)
	h.must(err)
	if size, err := jpeg.DecodeConfig(bytes.NewReader(stored)); err != nil || size.Width != 48 || size.Height != 64 {
		t.Errorf("kept %dx%d, %v", size.Width, size.Height, err)
	}

	// One kept as it was drawn before: not turned, so only the file as sent tells that it is the same.
	h.must(h.store.DeleteReceipt(t.Context(), id, out.ReceiptID))
	_, _, err = h.store.AddReceipt(t.Context(), id, model.NewReceipt{Image: b.Bytes(), Sent: sent})
	h.must(err)
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(sent), "kind": "photo"}, &out)
	if !out.AlreadyThere || out.Receipts != 1 {
		t.Errorf("sent again: %+v", out)
	}
}

func TestTwoPapersAreAddedAndToldApartAndThePurchaseIsListedOnce(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	var first, second receiptAttached
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(pdfOf(500)), "kind": "pdf", "name": "Order"}, &first)
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(pdfOf(700)), "kind": "pdf", "name": "Fees"}, &second)
	if second.AlreadyThere || second.ReceiptID == first.ReceiptID || second.Receipts != 2 {
		t.Fatalf("second: %+v", second)
	}

	var one onePurchase
	said, _ := call(t, h.claude(h.sam.Email), "get_purchase", map[string]any{"id": id}, &one)
	if len(one.Receipts) != 2 || !one.Purchase.HasReceipt || one.Purchase.ReceiptCount != 2 || !strings.Contains(said, "2 receipts") {
		t.Fatalf("get_purchase %q: %+v", said, one)
	}
	for i, want := range []struct {
		name string
		size int
	}{{"Order", 500}, {"Fees", 700}} {
		got := one.Receipts[i]
		if got.Untrusted.Name != want.name || got.Size != want.size || got.Kind != "pdf" || got.By != "Claude" || got.Day == "" || got.ID == 0 {
			t.Errorf("receipt %d: %+v", i, got)
		}
	}
	if parts := h.shown(alex, map[string]any{"id": id}); len(parts) != 0 {
		t.Errorf("with two receipts %d contents came unasked", len(parts))
	}

	for tool, args := range map[string]map[string]any{
		"list_purchases": {"from": "2027-05-01"}, "find_purchases": {"text": "grocer"}, "get_period": {},
	} {
		var raw any
		call(t, alex, tool, args, &raw)
		data, err := json.Marshal(raw)
		h.must(err)
		if n := strings.Count(string(data), `"id":"`+id+`"`); n != 1 {
			t.Errorf("%s lists the purchase %d times", tool, n)
		}
		if !strings.Contains(string(data), `"receiptCount":2`) || !strings.Contains(string(data), `"hasReceipt":true`) {
			t.Errorf("%s does not count the receipts: %s", tool, data)
		}
	}
}

func TestOneReceiptsContentsComeByItsID(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	photo, pdf := []byte("\xff\xd8\xff\xe0 pretend photo \xff\xd9"), pdfOf(400)
	first, second := h.keep(id, photo, "Slip"), h.keep(id, pdf, "Fees")
	large := h.keep(id, pdfOf(maxEmbeddedPDF+1), "Catalogue")
	sam := h.claude(h.sam.Email)

	parts := h.shown(sam, map[string]any{"id": id, "receipt": second})
	if len(parts) != 1 {
		t.Fatalf("%d contents, want 1", len(parts))
	}
	if emb, ok := parts[0].(*sdk.EmbeddedResource); !ok || !bytes.Equal(emb.Resource.Blob, pdf) || emb.Resource.URI != "receipt://"+id+"/"+fmtID(second) {
		t.Errorf("the second: %#v", parts[0])
	}
	parts = h.shown(sam, map[string]any{"id": id, "receipt": first})
	if img, ok := parts[0].(*sdk.ImageContent); !ok || !bytes.Equal(img.Data, photo) {
		t.Errorf("the first: %#v", parts[0])
	}
	var one onePurchase
	said, _ := call(t, sam, "get_purchase", map[string]any{"id": id, "receipt": large}, &one)
	if !strings.Contains(said, "too large to show here") || len(h.shown(sam, map[string]any{"id": id, "receipt": large})) != 0 {
		t.Errorf("a large PDF: %q", said)
	}
}

func TestTheSameFileIsKeptOnceAlsoWhenThePurchaseIsFullAndAnEleventhIsRefused(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	send := map[string]any{"purchase_id": id, "content": b64(pdfOf(300)), "kind": "pdf", "name": "Order"}
	var first, again receiptAttached
	call(t, alex, "attach_receipt", send, &first)
	said, failed := call(t, alex, "attach_receipt", send, &again)
	if failed || !again.AlreadyThere || again.ReceiptID != first.ReceiptID || again.Receipts != 1 || !strings.Contains(said, "already") {
		t.Fatalf("again: %v %q %+v", failed, said, again)
	}
	for i := range model.MaxReceipts - 1 {
		h.keep(id, pdfOf(400+i), "Paper")
	}
	_, failed = call(t, alex, "attach_receipt", send, &again)
	if failed || !again.AlreadyThere || again.Receipts != model.MaxReceipts {
		t.Errorf("again when full: %v %+v", failed, again)
	}
	var r refusal
	_, failed = call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(pdfOf(999)), "kind": "pdf"}, &r)
	if !failed || r.Error.Code != ProblemTooMany || !strings.Contains(r.Error.Message, "is full: it takes 10 receipts at most") || !strings.Contains(r.Error.Message, "Skip this one and report it") {
		t.Errorf("the 11th: %v %+v", failed, r)
	}
	if n := len(h.held(id)); n != model.MaxReceipts {
		t.Errorf("the purchase holds %d", n)
	}
	var made receiptLink
	said, failed = call(t, alex, "create_receipt_link", map[string]any{"purchase_id": id}, &made)
	if failed || made.URL == "" || made.Receipts != model.MaxReceipts || !strings.Contains(said, "is full: it takes 10 receipts at most") || !strings.Contains(made.Instructions, "is full: it takes 10 receipts at most") {
		t.Errorf("a link for a full purchase: %v %q %+v", failed, said, made)
	}
}

func TestRemovingAReceiptLeavesTheOthersAndAnIDThatIsNotThereRemovesNothing(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	h.keep(id, pdfOf(300), "Order")
	fees := h.keep(id, pdfOf(400), "Fees")
	h.keep(id, pdfOf(500), "Slip")
	alex := h.claude(h.alex.Email)
	var out receiptRemoved
	call(t, alex, "remove_receipt", map[string]any{"purchase_id": id, "receipt_id": fees}, &out)
	if out.Removed.Untrusted.Name != "Fees" || out.Removed.ID != fees || out.Receipts != 2 || !slices.Equal(h.held(id), []string{"Order", "Slip"}) {
		t.Fatalf("answer %+v, held %v", out, h.held(id))
	}
	for name, args := range map[string]struct {
		tool string
		in   map[string]any
	}{
		"remove again": {"remove_receipt", map[string]any{"purchase_id": id, "receipt_id": fees}},
		"look":         {"get_purchase", map[string]any{"id": id, "receipt": fees}},
	} {
		var r refusal
		_, failed := call(t, alex, args.tool, args.in, &r)
		if !failed || r.Error.Code != model.ProblemNotFound || !strings.Contains(r.Error.Message, "Look at get_purchase once") {
			t.Errorf("%s: %v %+v", name, failed, r)
		}
	}
	res, err := alex.CallTool(t.Context(), &sdk.CallToolParams{Name: "remove_receipt", Arguments: map[string]any{"purchase_id": id}})
	if err == nil && !res.IsError {
		t.Error("remove_receipt without a receipt_id was taken")
	}
	if n := len(h.held(id)); n != 2 {
		t.Errorf("the purchase holds %d", n)
	}
}

func TestAReceiptIsNotReachedThroughAnotherPurchase(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id, other := h.idOf("Corner Grocer"), h.idOf("Harbour Bakery")
	theirs := h.keep(id, pdfOf(300), "Order")
	h.keep(other, pdfOf(400), "Bread")
	h.keep(other, pdfOf(500), "Cake")
	alex := h.claude(h.alex.Email)
	for tool, args := range map[string]map[string]any{
		"get_purchase":   {"id": other, "receipt": theirs},
		"remove_receipt": {"purchase_id": other, "receipt_id": theirs},
	} {
		res, err := alex.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: args})
		h.must(err)
		if !res.IsError || len(res.Content) != 2 {
			t.Errorf("%s: error %v, %d parts", tool, res.IsError, len(res.Content))
		}
	}
	if !slices.Equal(h.held(id), []string{"Order"}) || len(h.held(other)) != 2 {
		t.Errorf("held %v and %v", h.held(id), h.held(other))
	}
}

func TestNoToolTellsOrChangesTheReceiptsOfAnAccountThePersonCannotSee(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	private := h.samsOwn()
	const secret = "Surprise"
	kept := h.keep(private, pdfOf(300), secret)
	alex := h.claude(h.alex.Email)
	for _, one := range []struct {
		tool, key string
		more      map[string]any
	}{
		{"get_purchase", "id", nil},
		{"get_purchase", "id", map[string]any{"receipt": kept}},
		{"create_receipt_link", "purchase_id", map[string]any{"name": "Order"}},
		{"attach_receipt", "purchase_id", map[string]any{"content": b64(pdfOf(300)), "kind": "pdf"}},
		{"attach_receipt", "purchase_id", map[string]any{"content": b64(pdfOf(600)), "kind": "pdf"}},
		{"remove_receipt", "purchase_id", map[string]any{"receipt_id": kept}},
	} {
		answer := func(id string) string {
			args := maps.Clone(one.more)
			if args == nil {
				args = map[string]any{}
			}
			args[one.key] = id
			res, err := alex.CallTool(t.Context(), &sdk.CallToolParams{Name: one.tool, Arguments: args})
			h.must(err)
			if !res.IsError {
				t.Errorf("%s %v: not refused", one.tool, one.more)
			}
			data, err := json.Marshal(res)
			h.must(err)
			return string(data)
		}
		hidden, never := answer(private), answer("no-such-purchase")
		if hidden != never || strings.Contains(hidden, secret) {
			t.Errorf("%s %v tells them apart: %s against %s", one.tool, one.more, hidden, never)
		}
	}
	if !slices.Equal(h.held(private), []string{secret}) {
		t.Errorf("held %v", h.held(private))
	}
}

func TestAReceiptThatIsNotWhatItSaysItIsIsRefusedAndNothingIsKept(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	for name, args := range map[string]map[string]any{
		"a pdf sent as a photo": {"content": b64(pdfOf(300)), "kind": "photo"},
		"a photo sent as a pdf": {"content": b64(bigPhoto(t)), "kind": "pdf"},
		"a pdf without its end": {"content": b64([]byte("%PDF-1.4 and then nothing")), "kind": "pdf"},
		"text as a photo":       {"content": b64([]byte("hello")), "kind": "photo"},
		"not base64":            {"content": "***", "kind": "photo"},
		"a made-up kind":        {"content": b64(pdfOf(300)), "kind": "word"},
		"a pdf over the cap":    {"content": b64(pdfOf(receipt.MaxReceiptBytes + 1)), "kind": "pdf"},
		"a photo over the cap":  {"content": b64(append(bigPhoto(t), make([]byte, receipt.MaxReceiptBytes)...)), "kind": "photo"},
	} {
		args["purchase_id"] = id
		var r refusal
		_, failed := call(t, alex, "attach_receipt", args, &r)
		if !failed || r.Error.Message == "" {
			t.Errorf("%s: %v %+v", name, failed, r)
		}
	}
	// The start of a PNG of 3200 x 3200, 16 bits, four channels, interlaced.
	head := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), 3200), 3200)
	head = append(head, 16, 6, 0, 0, 1)
	costly := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), head...)
	costly = binary.BigEndian.AppendUint32(costly, crc32.ChecksumIEEE(head))
	var r refusal
	const said = "Opening this picture would take too much memory. Send a smaller copy, or skip this receipt and report it."
	if _, failed := call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(costly), "kind": "photo"}, &r); !failed || r.Error.Message != said {
		t.Errorf("a picture that costs too much to open: %v %+v", failed, r)
	}
	if len(h.held(id)) != 0 {
		t.Error("a refused receipt was kept")
	}
}

func TestARoughlyThreeMegabyteReceiptGetsThroughTheBodyCap(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	var out receiptAttached
	call(t, h.claude(h.alex.Email), "attach_receipt", map[string]any{"purchase_id": id, "content": b64(pdfOf(receipt.MaxReceiptBytes - 10)), "kind": "pdf"}, &out)
	if out.Kind != "pdf" {
		t.Errorf("answer: %+v", out)
	}
}

func TestGetPurchaseEmbedsASmallPDFAndNeverSendsAPDFAsAnImage(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	pdf := pdfOf(2000)
	receipt := h.keep(id, pdf, "Order")
	parts := h.shown(h.claude(h.sam.Email), map[string]any{"id": id, "receipt": receipt})
	if len(parts) != 1 {
		t.Fatalf("%d contents, want 1", len(parts))
	}
	emb, ok := parts[0].(*sdk.EmbeddedResource)
	if !ok || emb.Resource.MIMEType != "application/pdf" || emb.Resource.URI != "receipt://"+id+"/"+fmtID(receipt) || !bytes.Equal(emb.Resource.Blob, pdf) {
		t.Fatalf("part: %#v", parts[0])
	}
}

func TestGetPurchaseDoesNotEmbedAPDFOverAMegabyteAndSaysSo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	large := h.keep(id, pdfOf(maxEmbeddedPDF+1), "Order")
	res, err := h.claude(h.sam.Email).CallTool(t.Context(), &sdk.CallToolParams{Name: "get_purchase", Arguments: map[string]any{"id": id, "receipt": large}})
	h.must(err)
	if len(res.Content) != 2 || !strings.Contains(res.Content[0].(*sdk.TextContent).Text, "too large to show here") {
		t.Errorf("%d parts, text %q", len(res.Content), res.Content[0].(*sdk.TextContent).Text)
	}
}

func TestAReceiptOnAPurchaseOutOfReachCannotBeAttachedOrRemoved(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	old := h.idOf("Winter Market")
	kept := h.keep(old, pdfOf(300), "Order")
	sam := h.claude(h.sam.Email)
	for name, args := range map[string]struct {
		tool string
		in   map[string]any
	}{
		"attach": {"attach_receipt", map[string]any{"purchase_id": old, "content": b64(bigPhoto(t)), "kind": "photo"}},
		"remove": {"remove_receipt", map[string]any{"purchase_id": old, "receipt_id": kept}},
	} {
		var r refusal
		_, failed := call(t, sam, args.tool, args.in, &r)
		if !failed || (r.Error.Code != model.ProblemNotFound && r.Error.Code != model.ProblemOutOfReach) {
			t.Errorf("%s: %v %+v", name, failed, r)
		}
		if !slices.Equal(h.held(old), []string{"Order"}) {
			t.Errorf("%s changed what is kept: %v", name, h.held(old))
		}
	}
}

func TestAnOverLongNoteOnAPurchaseOutOfReachIsNotFoundNotBadInput(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	old := h.idOf("Winter Market")
	var r refusal
	_, failed := call(t, h.claude(h.sam.Email), "set_purchase_note", map[string]any{"purchase_id": old, "note": strings.Repeat("a", model.MaxNote+1)}, &r)
	if !failed || (r.Error.Code != model.ProblemNotFound && r.Error.Code != model.ProblemOutOfReach) {
		t.Errorf("out of reach: %v %+v", failed, r)
	}
}

// wrapped is b64 broken into lines of 76 columns, as mail and many tools write it.
func wrapped(b []byte) string {
	s, sb := b64(b), strings.Builder{}
	for len(s) > 76 {
		sb.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	sb.WriteString(s)
	return sb.String()
}

func TestAReceiptJustUnderTheCapGetsThroughWhenItsBase64IsWrappedAndOneOverIsRefused(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	var out receiptAttached
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": wrapped(pdfOf(receipt.MaxReceiptBytes - 10)), "kind": "pdf"}, &out)
	if out.Kind != "pdf" {
		t.Errorf("wrapped, under the cap: %+v", out)
	}
	var r refusal
	_, failed := call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": wrapped(pdfOf(receipt.MaxReceiptBytes + 100)), "kind": "pdf"}, &r)
	if !failed || r.Error.Code != model.ProblemBadRequest {
		t.Errorf("wrapped, over the cap: %v %+v", failed, r)
	}
}

type madeLink struct {
	URL          string `json:"url"`
	Instructions string `json:"instructions"`
}

func TestAReceiptLinksCommandShowsWhatAnsweredItAndWhichAnswerMeansAttached(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var made, forApps madeLink
	alex := h.claude(h.alex.Email)
	file := pdfOf(300)
	sum := sha256.Sum256(file)
	call(t, alex, "create_receipt_link", map[string]any{"purchase_id": h.idOf("Corner Grocer"), "size_bytes": len(file), "sha256": hex.EncodeToString(sum[:])}, &made)
	_, token, ok := strings.Cut(made.URL, "#")
	if !ok {
		t.Fatalf("the link is %q", made.URL)
	}
	call(t, alex, "create_receipt_link", map[string]any{"purchase_id": h.idOf("Corner Grocer")}, &forApps)
	if strings.Contains(forApps.Instructions, "curl") {
		t.Errorf("a link for another app comes with a command: %s", forApps.Instructions)
	}
	for _, want := range []string{"give the url whole to the mail connector's upload tool", "size_bytes and sha256", "send the same file once more", "skip this receipt and report it"} {
		if !strings.Contains(forApps.Instructions, want) {
			t.Errorf("a link for another app does not say %q: %s", want, forApps.Instructions)
		}
	}
	// A mail connector may make a photo smaller itself; only a file in the sandbox is Claude's to shrink.
	if got := forApps.Instructions; !strings.Contains(got, "all the same") || strings.Contains(got, "shrink a larger one first") {
		t.Errorf("a link for another app has Claude skip or shrink a large photo: %s", got)
	}
	if !strings.Contains(made.Instructions, "shrink a larger one first") {
		t.Errorf("a link for a file in the sandbox does not say to shrink a larger one: %s", made.Instructions)
	}
	for name, args := range map[string]map[string]any{
		"the size alone":    {"size_bytes": 5},
		"the SHA-256 alone": {"sha256": hex.EncodeToString(sum[:])},
		"no SHA-256":        {"size_bytes": 5, "sha256": "abc"},
		"too large":         {"size_bytes": receipt.MaxReceiptBytes + 1, "sha256": hex.EncodeToString(sum[:])},
		"a negative size":   {"size_bytes": -1, "sha256": hex.EncodeToString(sum[:])},
	} {
		args["purchase_id"] = h.idOf("Corner Grocer")
		var r refusal
		if _, failed := call(t, alex, "create_receipt_link", args, &r); !failed || !strings.HasPrefix(r.Error.Message, "No link was made") {
			t.Errorf("%s: %v %+v", name, failed, r)
		}
	}
	list, err := alex.ListTools(t.Context(), nil)
	h.must(err)
	texts := map[string]string{"the instructions": strings.ReplaceAll(made.Instructions, token, "<token>")}
	for _, tool := range list.Tools {
		if tool.Name == "attach_receipt" && !strings.Contains(tool.Description, "call once more; if that fails too, look at get_purchase's receipts and, where it is not among them, skip this receipt and report it") {
			t.Errorf("attach_receipt does not have a lost answer looked into: %s", tool.Description)
		}
		if tool.Name == "create_receipt_link" {
			texts["the description"] = strings.ReplaceAll(tool.Description, "https://<host>", "https://budget.example.test")
			if !strings.Contains(tool.Description, "First look at get_purchase's receipts") {
				t.Error("the description does not say to look for a receipt before asking for a link")
			}
			if !strings.Contains(tool.Description, "may be made smaller by the mail connector") {
				t.Errorf("the description has Claude skip a large mail photo: %s", tool.Description)
			}
		}
	}
	for name, text := range texts {
		for _, want := range []string{
			`curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST -H 'X-Upload-Token: <token>' --data-binary @FILE 'https://budget.example.test/drop'`,
			"The address alone, without the header, is refused",
			"attached only when the answer is this app's JSON with purchase_id",
			"once more to the same link",
			"skip this receipt and report it",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s do not say %q:\n%s", name, want, text)
			}
		}
	}
}

func TestARefusedReceiptLinkSaysWhatToDoWithNobodyToAsk(t *testing.T) {
	t.Parallel()
	var many []model.Entry
	for i := range 51 {
		many = append(many, shop(bought("2027-05-01", "1111", model.Cents(100+i)), "Crowded Stall"))
	}
	h := newHome(t, many...)
	sam := h.claude(h.sam.Email)
	refused := func(id string, code model.ProblemCode) string {
		t.Helper()
		var r refusal
		if _, failed := call(t, sam, "create_receipt_link", map[string]any{"purchase_id": id}, &r); !failed || r.Error.Code != code || !strings.Contains(r.Error.Message, "skip this receipt and report it") {
			t.Errorf("%s: %v %+v", id, failed, r)
		}
		return r.Error.Message
	}
	if old, made := refused(h.idOf("Winter Market"), model.ProblemNotFound), refused("no-such-purchase", model.ProblemNotFound); old != made {
		t.Errorf("a purchase out of reach %q and none at all %q can be told apart", old, made)
	}
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	var ids []string
	for _, e := range l.Entries {
		if e.Creditor.Name == "Crowded Stall" {
			ids = append(ids, e.ID())
		}
	}
	for _, id := range ids[:50] {
		if _, failed := call(t, sam, "create_receipt_link", map[string]any{"purchase_id": id}, &map[string]any{}); failed {
			t.Fatal("a run of a few dozen links was refused")
		}
	}
	if said := refused(ids[50], ProblemTooMany); !strings.Contains(said, "Send nothing just to use one up") {
		t.Errorf("with every link waiting it says %q", said)
	}
}

func TestEveryReceiptRefusalSaysWhatToDoNext(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id, old := h.idOf("Corner Grocer"), h.idOf("Winter Market")
	kept := h.keep(id, pdfOf(300), "Order")
	alex, sam := h.claude(h.alex.Email), h.claude(h.sam.Email)
	const (
		lookAgain  = "look for it again in a list; if it is not there, skip this receipt and report it."
		notRemoved = "look for it again in a list; if it is not there, report that the receipt was not removed."
		rightFile  = " Send the right file, or skip this receipt and report it."
		smaller    = " Send a smaller one, or skip this receipt and report it."
		later      = "Wait a minute and call once more; if that fails too, "
	)
	attach := func(id string, content, kind string) map[string]any {
		return map[string]any{"purchase_id": id, "content": content, "kind": kind}
	}
	calls := []struct {
		tool string
		in   func(id string) map[string]any
		gone string
	}{
		{"create_receipt_link", func(id string) map[string]any { return map[string]any{"purchase_id": id} }, lookAgain},
		{"attach_receipt", func(id string) map[string]any { return attach(id, b64(pdfOf(300)), "pdf") }, lookAgain},
		{"remove_receipt", func(id string) map[string]any { return map[string]any{"purchase_id": id, "receipt_id": kept} }, notRemoved},
		{"get_purchase", func(id string) map[string]any { return map[string]any{"id": id, "receipt": kept} }, lookAgain},
		{"get_purchase", func(id string) map[string]any { return map[string]any{"id": id} }, "look for it again in a list; if it is not there, report that it could not be shown."},
	}
	refused := func(cs *sdk.ClientSession, tool string, args map[string]any, next string) problem {
		t.Helper()
		var r refusal
		if _, failed := call(t, cs, tool, args, &r); !failed || !strings.HasSuffix(r.Error.Message, next) {
			t.Errorf("%s: failed %v with %q, want it to end %q", tool, failed, r.Error.Message, next)
		}
		return r.Error
	}

	private := h.samsOwn()
	for _, c := range calls {
		unknown := refused(alex, c.tool, c.in("no-such-purchase"), c.gone)
		if unseen := refused(alex, c.tool, c.in(private), c.gone); unseen != unknown {
			t.Errorf("%s tells an unseen purchase %+v from an unknown one %+v", c.tool, unseen, unknown)
		}
		past, none := refused(sam, c.tool, c.in(old), c.gone), refused(sam, c.tool, c.in("no-such-purchase"), c.gone)
		if past != none {
			t.Errorf("%s tells a purchase out of reach %+v from an unknown one %+v", c.tool, past, none)
		}
	}
	for _, c := range []struct {
		content, kind, next string
	}{
		{b64([]byte("%PDF-1.4 and then nothing")), "pdf", rightFile},
		{b64([]byte("hello")), "photo", rightFile},
		{"***", "photo", rightFile},
		{b64(pdfOf(receipt.MaxReceiptBytes + 1)), "pdf", smaller},
		{b64(pdfOf(receipt.MaxReceiptBytes + 100)), "pdf", smaller},
	} {
		refused(alex, "attach_receipt", attach(id, c.content, c.kind), c.next)
	}

	h.shut.Store(true)
	h.must(h.store.Close())
	for _, c := range calls {
		_, gaveUp, _ := strings.Cut(c.gone, "if it is not there, ")
		if got := refused(alex, c.tool, c.in(id), later+gaveUp); got.Code != model.ProblemInternal {
			t.Errorf("%s with the store shut: %+v", c.tool, got)
		}
	}
}

func TestANoteWrittenFromAnOlderReadingOfItIsRefused(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	call(t, alex, "set_purchase_note", map[string]any{"purchase_id": id, "note": "from the phone"}, &noteAnswer{})
	var r refusal
	_, failed := call(t, alex, "set_purchase_note", map[string]any{"purchase_id": id, "note": "mine", "was": ""}, &r)
	if !failed || r.Error.Code != model.ProblemChanged {
		t.Fatalf("a stale write: %v %+v", failed, r)
	}
	var set noteAnswer
	call(t, alex, "set_purchase_note", map[string]any{"purchase_id": id, "note": "from the phone, and mine", "was": "from the phone"}, &set)
	if set.After.Untrusted.Note != "from the phone, and mine" || set.Before.Untrusted.Note != "from the phone" {
		t.Errorf("writing over what was read: %+v", set)
	}
}
