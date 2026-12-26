package mcp

import (
	"crypto/sha256"
	"encoding/hex"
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
	if sum := sha256.Sum256(got); !strings.Contains(res, `"sha256":"`+hex.EncodeToString(sum[:])+`"`) && !strings.Contains(res, `\"sha256\":\"`+hex.EncodeToString(sum[:])) {
		t.Errorf("the answer does not give the fingerprint of the bytes sent: %s", res)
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

// copyRefusal is what a refused copy says: its own words, and the other app's apart from them.
type copyRefusal struct {
	Error struct {
		Message   string `json:"message"`
		Untrusted struct {
			Reason string `json:"reason"`
		} `json:"untrusted"`
	} `json:"error"`
}

func (h *home) refusal(cs *sdk.ClientSession, id string, receipt int64) (message, theirs string) {
	h.t.Helper()
	var r copyRefusal
	if _, failed := call(h.t, cs, "copy_receipt_to_app", map[string]any{"purchase_id": id, "receipt_id": receipt, "link": otherApp + dropCode}, &r); !failed {
		h.t.Fatal("not refused")
	}
	return r.Error.Message, r.Error.Untrusted.Reason
}

// tells fails unless message holds every one of want and none of never.
func tells(t *testing.T, message string, want, never []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(message, w) {
			t.Errorf("does not say %q: %s", w, message)
		}
	}
	for _, n := range never {
		if strings.Contains(message, n) {
			t.Errorf("says %q: %s", n, message)
		}
	}
}

func TestARefusalGivesTheOtherAppsWordsApartAndNoNewLinkAfterAnUnclearCopy(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	kept := h.keep(id, pdfOf(300), "Oven")
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusGone)
		_, _ = io.WriteString(w, `{"error":"the link is over `+strings.Repeat("y", 2000)+`"}`)
	})
	message, theirs := h.refusal(h.claude(h.alex.Email), id, kept)
	if !strings.HasPrefix(theirs, "the link is over") || len(theirs) > maxText {
		t.Errorf("their words: %q", theirs)
	}
	tells(t, message, []string{"If an earlier copy of this receipt ended unclear", "get no new link"}, []string{"the link is over"})
}

func TestAFileTheAppMayHaveKeptIsNeverToldAsNotTaken(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	kept := h.keep(id, pdfOf(300), "Oven")
	stored, wait := 0, ""
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		stored++
		w.Header().Set("Retry-After", wait)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"error":"The app did not answer `+dropCode+`"}`)
	})
	cs := h.claude(h.alex.Email)
	message, theirs := h.refusal(cs, id, kept)
	if stored != 1 || theirs != "The app did not answer [code]" {
		t.Errorf("sent %d times, their words %q", stored, theirs)
	}
	tells(t, message, []string{"not known whether", "Do not copy it again now: wait a minute and look in that app",
		"Only if the file is not there, call once more with the same link", "unclear too", "skip this receipt and report it",
		"refused as unknown, used or expired", "get no new link, look again"},
		[]string{"did not take", "Nothing was sent", "ask that app for a new", "did not answer"})

	wait = "900"
	message, _ = h.refusal(cs, id, kept)
	tells(t, message, []string{"wait 900 seconds and look", "once more with the same link"}, nil)
}

func TestWhatNeverLeftMayGoByTheSameLinkAgain(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	kept := h.keep(id, pdfOf(300), "Oven")
	h.handing(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	message, _ := h.refusal(h.claude(h.alex.Email), id, kept)
	tells(t, message, []string{"Nothing was sent", "with the same link", "get no new link", "not known"}, []string{"new one", "Ask that app"})
	said, refused := h.copied(h.claude(h.alex.Email), id, kept, "https://else.example.com/drop#"+dropCode)
	if !refused {
		t.Errorf("a link elsewhere was taken: %s", said)
	}
	tells(t, said, []string{"Nothing was sent", "get no new link", "not known"}, nil)
}

func TestTheNameSentIsTheNameAnsweredAndFitsTheOtherApp(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	var sent string
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		sent, _ = url.PathUnescape(r.Header.Get("X-Drop-Name"))
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, `{"id":1}`)
	})
	cs := h.claude(h.alex.Email)
	// 80 characters of 4 bytes are more than a name may be.
	long := strings.Repeat("\U0001D11E", 80)
	for i, one := range []struct{ kept, want string }{
		{".", "Receipt.pdf"},
		{". . Oven", "Oven.pdf"},
		{long, strings.Repeat("\U0001D11E", 62) + ".pdf"},
	} {
		var out receiptCopied
		kept := h.keep(id, pdfOf(300+i), one.kept)
		if _, failed := call(t, cs, "copy_receipt_to_app", map[string]any{"purchase_id": id, "receipt_id": kept, "link": otherApp + dropCode}, &out); failed {
			t.Fatalf("%q was refused", one.kept)
		}
		if sent != one.want || out.Untrusted.Name != one.want {
			t.Errorf("%q: sent %q, answered %q, want %q", one.kept, sent, out.Untrusted.Name, one.want)
		}
	}
}

func TestAReceiptThatIsNotThePersonsToSeeAnswersAsOneThatIsNotThereAndNothingIsSent(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	conn, err := h.store.Ledger(t.Context())
	h.must(err)
	// read takes a new statement of the shared account, with only these pending purchases on it.
	read := func(after time.Duration, pending ...model.Entry) {
		t.Helper()
		l, err := h.store.Ledger(t.Context())
		h.must(err)
		h.must(noKeys(h.store.SaveRead(t.Context(), model.Read{Connection: conn.Connections[0].ID, At: noon.Add(after), Accounts: []model.AccountRead{{
			Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 50000}, Entries: pending,
		}}})))
	}
	// gone keeps a receipt on a pending purchase, which then leaves the statement unbooked.
	gone := func(after time.Duration, shopName string, file []byte) (string, int64) {
		t.Helper()
		e := shop(bought("2027-05-04", "3333", model.Cents(len(file))), shopName)
		e.Status = model.StatusPending
		read(after, e)
		id := h.idOf(shopName)
		kept := h.keep(id, file, shopName)
		read(after + time.Second)
		return id, kept
	}
	asideID, aside := gone(-7*time.Minute, "Old Hold", pdfOf(301))
	read(15 * 24 * time.Hour)
	waitingID, waiting := gone(15*24*time.Hour+time.Minute, "New Hold", pdfOf(302))

	mine := h.idOf("Harbour Bakery")
	removed := h.keep(mine, pdfOf(303), "Removed")
	h.must(h.store.DeleteReceipt(t.Context(), mine, removed))
	private := h.samsOwn()
	surprise := h.keep(private, pdfOf(304), "Surprise")
	old := h.idOf("Winter Market")
	before := h.keep(old, pdfOf(305), "Before Sam joined")

	h.handing(func(http.ResponseWriter, *http.Request) { t.Error("sent") })
	ask := func(cs *sdk.ClientSession, id string, receipt int64) string {
		t.Helper()
		said, refused := h.copied(cs, id, receipt, otherApp+dropCode)
		if !refused {
			t.Errorf("copied: %s", said)
		}
		return said
	}
	alex, sam := h.claude(h.alex.Email), h.claude(h.sam.Email)
	never := ask(alex, "no-such-purchase", 1)
	for name, one := range map[string]struct {
		id      string
		receipt int64
	}{
		"waiting for its purchase":             {waitingID, waiting},
		"waiting, under a purchase one sees":   {mine, waiting},
		"set aside":                            {asideID, aside},
		"set aside, under a purchase one sees": {mine, aside},
		"another's private purchase":           {private, surprise},
		"private, under a purchase one sees":   {mine, surprise},
		"removed":                              {mine, removed},
		"never made":                           {mine, 12345},
	} {
		if said := ask(alex, one.id, one.receipt); said != never {
			t.Errorf("%s: %s, not %s", name, said, never)
		}
	}
	if said, unknown := ask(sam, old, before), ask(sam, "no-such-purchase", before); said != unknown {
		t.Errorf("before the look-back: %s, not %s", said, unknown)
	}
}

func TestAnOwnersRowFromBeforeTheirLookBackCanBeCopied(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	old := h.idOf("Winter Market")
	kept := h.keep(old, pdfOf(300), "Boots")
	h.must(h.store.GiveAccount(t.Context(), h.alex, "main", h.sam.ID))
	h.handing(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, `{"id":1}`)
	})
	if said, refused := h.copied(h.claude(h.sam.Email), old, kept, otherApp+dropCode); refused {
		t.Errorf("refused: %s", said)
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
