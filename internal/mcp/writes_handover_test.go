package mcp

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/handover"
	"github.com/rossetv/budget/internal/model"
)

const (
	otherApp = "https://files.example.com/drop#"
	dropCode = "abcdefghijklmnopqrstuvwxyz012345"
)

// handing serves h's household again, with one other app listed and handled by app.
func (h *home) handing(app http.HandlerFunc) {
	h.t.Helper()
	other := httptest.NewServer(app)
	h.t.Cleanup(other.Close)
	log := slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ch := Changes{Store: h.store, Handover: handover.New(map[string]string{otherApp: other.URL + "/drop"})}
	srv := httptest.NewServer(New(h.view, h.find, ch, access.New(team, audiences), log))
	h.t.Cleanup(srv.Close)
	h.url = srv.URL
}

func (h *home) copied(cs *sdk.ClientSession, id string, receipt int64, link string) (string, bool) {
	h.t.Helper()
	res, err := cs.CallTool(h.t.Context(), &sdk.CallToolParams{Name: "copy_receipt_to_app",
		Arguments: map[string]any{"purchase_id": id, "receipt_id": receipt, "link": link}})
	h.must(err)
	data, err := json.Marshal(res)
	h.must(err)
	return string(data), res.IsError
}

func TestAReceiptsStoredFileGoesToTheLinksAppUnderItsName(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	file := pdfOf(300)
	then := time.Date(2027, 1, 2, 8, 30, 0, 0, time.UTC)
	first, _, err := h.store.AddReceipt(t.Context(), id, model.NewReceipt{Image: file, Sent: file, Name: "Oven/warranty", At: then})
	h.must(err)
	// Adding the file again under another name renames nothing, so no name of today travels with the old date.
	kept := h.keep(id, file, "Pay this today")
	if kept != first.ID {
		t.Fatalf("kept twice: %d and %d", first.ID, kept)
	}
	var name, since string
	var got []byte
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		name, _ = url.PathUnescape(r.Header.Get("X-Drop-Name"))
		since = r.Header.Get("X-Drop-Since")
		got, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, `{"document":12}`)
	})
	cs := h.claude(h.alex.Email)
	res, refused := h.copied(cs, id, kept, otherApp+dropCode)
	if refused || name != "Oven-warranty.pdf" || since != "2027-01-02T08:30:00Z" || string(got) != string(file) || !strings.Contains(res, "document") {
		t.Fatalf("refused %v, name %q, since %q, %d bytes: %s", refused, name, since, len(got), res)
	}
	if strings.Contains(res, dropCode) || strings.Contains(h.log.String(), dropCode) {
		t.Error("the link's code is shown or logged")
	}

	list, err := cs.ListTools(t.Context(), nil)
	h.must(err)
	i := slices.IndexFunc(list.Tools, func(tool *sdk.Tool) bool { return tool.Name == "copy_receipt_to_app" })
	if i < 0 {
		t.Fatal("not offered")
	}
	if a := list.Tools[i].Annotations; a.ReadOnlyHint || *a.DestructiveHint || !*a.OpenWorldHint {
		t.Errorf("annotations %+v", a)
	}
}

func TestWhatDidNotArriveIsRefusedWithWhatToDo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	kept := h.keep(id, pdfOf(300), "Oven")
	status, body := http.StatusGone, `{"error":"the link is over\u202e `+strings.Repeat("y", 2000)+`"}`
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
	cs := h.claude(h.alex.Email)
	said, refused := h.copied(cs, id, kept, otherApp+dropCode)
	if !refused || !strings.Contains(said, "the link is over") || strings.Contains(said, "\u202e") || strings.Count(said, "y") > 3*maxText {
		t.Errorf("a refusal: %v %s", refused, said)
	}
	status, body = http.StatusBadGateway, ""
	if said, refused = h.copied(cs, id, kept, otherApp+dropCode); !refused || !strings.Contains(said, "Do not copy it again") {
		t.Errorf("unclear: %v %s", refused, said)
	}
	if said, refused = h.copied(cs, id, kept, "https://else.example.com/drop#"+dropCode); !refused || !strings.Contains(said, "Nothing was sent") {
		t.Errorf("a link elsewhere: %v %s", refused, said)
	}
	if said, refused = h.copied(cs, id, kept+1, otherApp+dropCode); !refused || !strings.Contains(said, "no receipt with that id") {
		t.Errorf("no such receipt: %v %s", refused, said)
	}
}

func TestAFileTheAppMayHaveKeptIsNeverToldAsNotTaken(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	kept := h.keep(id, pdfOf(300), "Oven")
	stored := 0
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		stored++
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"The app did not answer\u202e `+dropCode+`"}`)
	})
	said, failed := h.copied(h.claude(h.alex.Email), id, kept, otherApp+dropCode)
	if !failed || stored != 1 || !strings.Contains(said, "not known whether") || !strings.Contains(said, "Do not copy it again now. Wait a minute, then look in that app. "+
		"If the file is there, stop. If it is not, call once more with the same link") ||
		!strings.Contains(said, "unclear too, or you cannot look, skip this receipt and report it") || !strings.Contains(said, "The app did not answer") {
		t.Errorf("sent %d times, %v: %s", stored, failed, said)
	}
	for _, never := range []string{"did not take", "Nothing was sent", "ask that app for a new", "\u202e", dropCode} {
		if strings.Contains(said, never) {
			t.Errorf("says %q: %s", never, said)
		}
	}
}

func TestTheWaitAnUnclearAnswerAsksForComesBeforeLooking(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	kept := h.keep(id, pdfOf(300), "Oven")
	wait := "30"
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Retry-After", wait)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	cs := h.claude(h.alex.Email)
	if said, _ := h.copied(cs, id, kept, otherApp+dropCode); !strings.Contains(said, "Wait 30 seconds, then look in that app") {
		t.Errorf("a short wait: %s", said)
	}
	wait = "301"
	if said, _ := h.copied(cs, id, kept, otherApp+dropCode); !strings.Contains(said, "301 seconds") || strings.Contains(said, "once more") {
		t.Errorf("a long wait: %s", said)
	}
}

func TestAReceiptOfAPurchaseThePersonCannotSeeIsNotSentAndAnswersAsOneThatIsNot(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	private := h.samsOwn()
	kept := h.keep(private, pdfOf(300), "Surprise")
	h.handing(func(http.ResponseWriter, *http.Request) { t.Error("sent") })
	cs := h.claude(h.alex.Email)
	hidden, refused := h.copied(cs, private, kept, otherApp+dropCode)
	never, _ := h.copied(cs, "no-such-purchase", kept, otherApp+dropCode)
	if !refused || hidden != never || strings.Contains(hidden, "Surprise") {
		t.Errorf("%s against %s", hidden, never)
	}
}

func TestWithNoAppListedThereIsNoCopyTool(t *testing.T) {
	t.Parallel()
	list, err := newHome(t).claude("alex@example.com").ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(list.Tools, func(tool *sdk.Tool) bool { return tool.Name == "copy_receipt_to_app" }) {
		t.Error("offered")
	}
}
