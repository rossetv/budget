package mcp

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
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

type receiptAnswer struct {
	Before receiptState `json:"before"`
	After  receiptState `json:"after"`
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
	var out receiptAnswer
	call(t, h.claude(h.alex.Email), "attach_receipt", map[string]any{"purchase_id": id, "content": b64(sent), "kind": "photo"}, &out)
	if out.Before.HadReceipt || out.After.Kind != "photo" {
		t.Fatalf("answer: %+v", out)
	}
	stored, _, err := h.store.Receipt(t.Context(), id)
	h.must(err)
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(stored))
	h.must(err)
	if bytes.Equal(stored, sent) || cfg.Width > 1600 {
		t.Errorf("kept as sent or not shrunk: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestAPDFReceiptIsKeptAsSentAndReplacingTellsWhatItHad(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	pdf := pdfOf(500)
	var first, second receiptAnswer
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(pdf), "kind": "pdf"}, &first)
	stored, _, err := h.store.Receipt(t.Context(), id)
	h.must(err)
	if first.After.Kind != "pdf" || !bytes.Equal(stored, pdf) {
		t.Fatalf("first: %+v", first)
	}
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": b64(bigPhoto(t)), "kind": "photo"}, &second)
	if !second.Before.HadReceipt || second.After.Kind != "photo" {
		t.Errorf("second: %+v", second)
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
	if _, _, err := h.store.Receipt(t.Context(), id); err == nil {
		t.Error("a refused receipt was kept")
	}
}

func TestARoughlyThreeMegabyteReceiptGetsThroughTheBodyCap(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	var out receiptAnswer
	call(t, h.claude(h.alex.Email), "attach_receipt", map[string]any{"purchase_id": id, "content": b64(pdfOf(receipt.MaxReceiptBytes - 10)), "kind": "pdf"}, &out)
	if out.After.Kind != "pdf" {
		t.Errorf("answer: %+v", out)
	}
}

func TestARemovedReceiptSaysWhetherThePurchaseHadOne(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	alex := h.claude(h.alex.Email)
	var none, had struct {
		Before receiptState `json:"before"`
	}
	call(t, alex, "remove_receipt", map[string]any{"purchase_id": id}, &none)
	_, err := h.store.SetReceipt(t.Context(), id, pdfOf(300))
	h.must(err)
	call(t, alex, "remove_receipt", map[string]any{"purchase_id": id}, &had)
	if none.Before.HadReceipt || !had.Before.HadReceipt || had.Before.Kind != "pdf" {
		t.Errorf("none %+v, had %+v", none, had)
	}
	if _, _, err := h.store.Receipt(t.Context(), id); err == nil {
		t.Error("the receipt is still there")
	}
}

func TestGetPurchaseEmbedsASmallPDFAndNeverSendsAPDFAsAnImage(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	sam := h.claude(h.sam.Email)
	pdf := pdfOf(2000)
	_, err := h.store.SetReceipt(t.Context(), id, pdf)
	h.must(err)
	res, err := sam.CallTool(t.Context(), &sdk.CallToolParams{Name: "get_purchase", Arguments: map[string]any{"id": id}})
	h.must(err)
	if len(res.Content) != 3 {
		t.Fatalf("%d parts, want 3", len(res.Content))
	}
	emb, ok := res.Content[2].(*sdk.EmbeddedResource)
	if !ok || emb.Resource.MIMEType != "application/pdf" || emb.Resource.URI != "receipt://"+id || !bytes.Equal(emb.Resource.Blob, pdf) {
		t.Fatalf("part: %#v", res.Content[2])
	}
	for _, c := range res.Content {
		if _, isImage := c.(*sdk.ImageContent); isImage {
			t.Error("a PDF was sent as an image")
		}
	}
}

func TestGetPurchaseDoesNotEmbedAPDFOverAMegabyteAndSaysSo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	_, err := h.store.SetReceipt(t.Context(), id, pdfOf(maxEmbeddedPDF+1))
	h.must(err)
	res, err := h.claude(h.sam.Email).CallTool(t.Context(), &sdk.CallToolParams{Name: "get_purchase", Arguments: map[string]any{"id": id}})
	h.must(err)
	if len(res.Content) != 2 || !strings.Contains(res.Content[0].(*sdk.TextContent).Text, "too large to show here") {
		t.Errorf("%d parts, text %q", len(res.Content), res.Content[0].(*sdk.TextContent).Text)
	}
}

func TestAReceiptOnAPurchaseOutOfReachCannotBeAttachedOrRemoved(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	old := h.idOf("Winter Market")
	pdf := pdfOf(300)
	_, err := h.store.SetReceipt(t.Context(), old, pdf)
	h.must(err)
	sam := h.claude(h.sam.Email)
	for name, args := range map[string]struct {
		tool string
		in   map[string]any
	}{
		"attach": {"attach_receipt", map[string]any{"purchase_id": old, "content": b64(bigPhoto(t)), "kind": "photo"}},
		"remove": {"remove_receipt", map[string]any{"purchase_id": old}},
	} {
		var r refusal
		_, failed := call(t, sam, args.tool, args.in, &r)
		if !failed || (r.Error.Code != model.ProblemNotFound && r.Error.Code != model.ProblemOutOfReach) {
			t.Errorf("%s: %v %+v", name, failed, r)
		}
		stored, _, err := h.store.Receipt(t.Context(), old)
		h.must(err)
		if !bytes.Equal(stored, pdf) {
			t.Errorf("%s changed the stored receipt", name)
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
	var out receiptAnswer
	call(t, alex, "attach_receipt", map[string]any{"purchase_id": id, "content": wrapped(pdfOf(receipt.MaxReceiptBytes - 10)), "kind": "pdf"}, &out)
	if out.After.Kind != "pdf" {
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
	var made madeLink
	alex := h.claude(h.alex.Email)
	call(t, alex, "create_receipt_link", map[string]any{"purchase_id": h.idOf("Corner Grocer")}, &made)
	_, token, ok := strings.Cut(made.URL, "#")
	if !ok {
		t.Fatalf("the link is %q", made.URL)
	}
	list, err := alex.ListTools(t.Context(), nil)
	h.must(err)
	texts := map[string]string{"the instructions": strings.ReplaceAll(made.Instructions, token, "<token>")}
	for _, tool := range list.Tools {
		if tool.Name == "create_receipt_link" {
			texts["the description"] = strings.ReplaceAll(tool.Description, "https://<host>", "https://budget.example.test")
			if !strings.Contains(tool.Description, "Look at hasReceipt first") {
				t.Error("the description does not say to look for a receipt before asking for a link")
			}
		}
	}
	for name, text := range texts {
		for _, want := range []string{
			`curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST -H 'X-Upload-Token: <token>' --data-binary @FILE 'https://budget.example.test/drop'`,
			"The address alone, without the header, is refused",
			"the url whole",
			"attached only when the answer is this app's JSON with purchase_id",
			"try once more at most, then skip this receipt and report it",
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
	for _, id := range append(slices.Repeat(ids[:1], 60), ids[1:50]...) {
		if _, failed := call(t, sam, "create_receipt_link", map[string]any{"purchase_id": id}, &map[string]any{}); failed {
			t.Fatal("a run of a few dozen links was refused")
		}
	}
	if said := refused(ids[50], ProblemTooMany); !strings.Contains(said, "Send nothing just to use one up") {
		t.Errorf("with every link waiting it says %q", said)
	}
}
