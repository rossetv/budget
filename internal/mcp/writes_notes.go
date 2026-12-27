package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/drop"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/view"
)

const attachedWhen = "The receipt is attached only when the answer is this app's JSON with purchase_id; already_there true means it was on the purchase before, which is a success too. JSON with error is the app's refusal, and says what to do next. " +
	"If no answer came, or anything else did, such as a redirect or a web page from something in front of the app, send the same file once more, which is safe as it is kept once. If that fails too, look at get_purchase's receipts and, where it is not among them, skip this receipt and report it. "

// publicAttachedWhen is attachedWhen for a link that takes its file once.
const publicAttachedWhen = "The receipt is attached only when the answer is this app's JSON with purchase_id; already_there true means it was on the purchase before, which is a success too. JSON with error is the app's refusal, and says what to do next. " +
	"If no answer came, or anything else did, such as a redirect or a web page from something in front of the app, look at get_purchase's receipts, as the link takes no file twice. Where it is not among them, send it once more to the same link; if that is refused as unknown, ask for one new link. If that fails too, skip this receipt and report it. "

// compareFirst is how a run tells, before sending, that a paper is there already.
const compareFirst = "First look at get_purchase's receipts: where one has the name, kind and size of the paper in hand, it is there already, so send nothing. "

func (t *tools) noteWrites(s *sdk.Server) {
	write(s, "set_purchase_note", fmt.Sprintf("Set the household's note on one purchase, by its id from a list, or clear it with an empty note. A note is one line of at most %d characters. The answer gives the note before and after.", model.MaxNote)+shared+privateToo, false, t.setNote)
	way := drop.Example()
	write(s, "create_receipt_link", fmt.Sprintf("Get a one-time link that adds one receipt, a photo or a PDF, to one purchase, by its id from a list. A purchase holds up to %d and adding never replaces one. Use it for any real file (a photo, a PDF, a mail attachment): the file goes straight to the app, never as text through a call. "+
		compareFirst+"Give each paper a name that tells it apart from the others. "+
		"Each file needs a link of its own; make it just before sending. "+
		"From a mail attachment, give purchase_id and name, and pass the url whole to the mail connector's upload tool, if it has one; that link ends after %d minutes. "+
		"From a file in your code sandbox, first run wc -c <FILE and sha256sum FILE and give both as size_bytes and sha256: that link takes only that file, once, ends after %d minutes and comes with the command to run, %s with the file's path for FILE. The address alone, without the header, is refused. If the command is blocked, the person adds the address's host under Settings, Capabilities, Additional allowed domains. "+
		"It takes a JPEG, PNG or PDF of at most %d MiB, a picture at most %d pixels a side. "+
		"A larger photo from a mail may be made smaller by the mail connector, so hand it over. "+
		"Where the purchase is full, skip this one and report it. "+
		"With a mail attachment: "+attachedWhen+"With a command: "+publicAttachedWhen+"The receipt is shared by the whole household.",
		model.MaxReceipts, int(drop.AppLife.Minutes()), int(drop.PublicLife.Minutes()), way.Command, receipt.MaxReceiptBytes>>20, receipt.MaxReceiptSide)+privateToo, false, t.createReceiptLink)
	write(s, "attach_receipt", fmt.Sprintf("Only for a tiny receipt you already hold in base64: for any real file use create_receipt_link, as base64 in a call is slow and easily cut short. Adds it to one purchase, by its id from a list. A purchase holds up to %d and adding never replaces one. "+
		compareFirst+"content is the file in base64, kind is photo (JPEG or PNG) or pdf, it may weigh at most %d MiB, and name is what tells this paper apart from the others. "+
		"Sending the same file again is safe: it is kept once, and the answer says already_there. If no answer came, call once more; if that fails too, look at get_purchase's receipts and, where it is not among them, skip this receipt and report it. Where the purchase is full, skip this one and report it.",
		model.MaxReceipts, receipt.MaxReceiptBytes>>20)+shared+privateToo, false, t.attachReceipt)
	write(s, "remove_receipt", "Remove one receipt from one purchase, by the purchase's id from a list and the receipt's id from get_purchase; its other receipts stay. It cannot be undone. The answer says which was removed. Where it says there is no such receipt, look at get_purchase once: where it shows the purchase and does not list that receipt, it is gone already, so do nothing more. A purchase that is not found says nothing about its receipts."+shared+privateToo, true, t.removeReceipt)
}

type noteIn struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Note       string `json:"note" jsonschema:"the note, one line; empty clears it"`
	// Was is left out to write whatever is there.
	Was *string `json:"was,omitempty" jsonschema:"the note as you last read it, empty for none: give it when what you write is built on it, and nothing is written if it has changed since"`
}

type noteText struct {
	Note string `json:"note"` // typed by a household member
}

type noteChanged struct {
	PurchaseID string `json:"purchase_id"`
	Before     struct {
		Untrusted noteText `json:"untrusted"`
	} `json:"before"`
	After struct {
		Untrusted noteText `json:"untrusted"`
	} `json:"after"`
}

// reached gives the purchase that this person may change, or model.ErrNotFound for any other.
func (t *tools) reached(ctx context.Context, id string) (model.Purchase, error) {
	if id == "" || len(id) > 200 {
		return model.Purchase{}, badInput{"purchase_id", "purchase_id is the id of a purchase, from a list of purchases."}
	}
	found, err := t.lookup(ctx, []string{id})
	if err != nil {
		return model.Purchase{}, err
	}
	if found[0].Found == nil {
		return model.Purchase{}, model.ErrNotFound
	}
	return found[0].Found.Purchase, nil
}

// Reach judges a purchase as the tools do for the person's own calls, for a file that arrives without them.
func Reach(v *view.View, people func(context.Context) ([]model.Person, error)) drop.Reach {
	return func(ctx context.Context, person int64, purchase string) (string, error) {
		all, err := people(ctx)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(all, func(p model.Person) bool { return p.ID == person })
		if i < 0 {
			return "", model.ErrNotFound
		}
		ctx = model.WithTimeZone(ctx, model.EffectiveTimeZone(all[i].TimeZone, ctx))
		p, err := (&tools{view: v, me: all[i]}).reached(ctx, purchase)
		if err != nil && problemOf(err).Code != model.ProblemInternal {
			err = model.ErrNotFound
		}
		return shopWhilePending(p), err
	}
}

// shopWhilePending is what tells a link that its id now names another purchase. A pending purchase's id holds its
// place among those of the same day and amount, which another can take after a read.
func shopWhilePending(p model.Purchase) string {
	if !p.Pending {
		return ""
	}
	return model.MerchantKey(p.Merchant)
}

func (t *tools) setNote(ctx context.Context, in noteIn) (any, string, error) {
	cur, err := t.reached(ctx, in.PurchaseID)
	if err != nil {
		return nil, "", err
	}
	note, err := model.CheckNote(&in.Note)
	if err != nil {
		return nil, "", err
	}
	// Without was, the note read a moment ago, so that the answer's before is what was written over.
	was := cur.Note
	if in.Was != nil {
		was = *in.Was
	}
	err = t.store.SetNote(ctx, in.PurchaseID, note, was)
	if errors.Is(err, model.ErrChanged) {
		return nil, "", plainRefusal{model.ProblemChanged, "Nothing was written: the note has changed since it was read. Look at get_purchase for the note as it is now, and write again with that as was, keeping what the other writer added where it still holds."}
	}
	if err != nil {
		return nil, "", err
	}
	var out noteChanged
	out.PurchaseID = in.PurchaseID
	out.Before.Untrusted.Note = cur.Note
	out.After.Untrusted.Note = note
	switch {
	case note == "" && cur.Note == "":
		return out, "It had no note, and has none.", nil
	case note == "":
		return out, "Note cleared.", nil
	}
	return out, "Note set.", nil
}

type receiptLink struct {
	Receipts     int    `json:"receipts"` // how many the purchase holds now
	URL          string `json:"url"`
	ExpiresAt    string `json:"expires_at"`
	Instructions string `json:"instructions"`
}

type linkIn struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Name       string `json:"name,omitempty" jsonschema:"a few words that tell this paper apart from the purchase's other receipts"`
	// Both or neither.
	SizeBytes int64  `json:"size_bytes,omitempty" jsonschema:"for a file in your code sandbox: its bytes, as wc -c counts them; give it with sha256"`
	SHA256    string `json:"sha256,omitempty" jsonschema:"for a file in your code sandbox: the SHA-256 of its bytes, 64 hex characters as sha256sum prints it; give it with size_bytes"`
}

// file is the one file a link is to take, or nil for a link for another app.
func (in linkIn) file() (*drop.File, error) {
	if in.SizeBytes == 0 && in.SHA256 == "" {
		return nil, nil
	}
	sum, err := hex.DecodeString(in.SHA256)
	switch {
	case in.SizeBytes == 0 || in.SHA256 == "":
		return nil, badInput{"size_bytes", "No link was made: size_bytes and sha256 go together. Run wc -c <FILE and sha256sum FILE and give both."}
	case in.SizeBytes < 0:
		return nil, badInput{"size_bytes", "No link was made: size_bytes is the file's bytes, as wc -c counts them."}
	case in.SizeBytes > receipt.MaxReceiptBytes:
		return nil, badInput{"size_bytes", fmt.Sprintf("No link was made: the file is too large, at most %d MiB. Make a smaller copy and give its size and SHA-256, or "+skipReceipt+".", receipt.MaxReceiptBytes>>20)}
	case err != nil || len(sum) != sha256.Size:
		return nil, badInput{"sha256", "No link was made: sha256 is the 64 hex characters that sha256sum prints for the file."}
	}
	return &drop.File{Size: in.SizeBytes, SHA256: [sha256.Size]byte(sum)}, nil
}

// receiptSeen is one receipt of a purchase. Its name was typed by a household member or by Claude.
type receiptSeen struct {
	ID        int64      `json:"id"`
	Kind      string     `json:"kind"` // photo or pdf; empty when not known
	Size      int        `json:"size"` // bytes
	Day       model.Date `json:"day"`  // the day it was added; empty when not known
	By        string     `json:"by"`   // "you", "Claude" or a person's name; empty when not known
	Untrusted struct {
		Name string `json:"name"`
	} `json:"untrusted"`
}

func seenReceipt(r model.Receipt) receiptSeen {
	out := receiptSeen{ID: r.ID, Kind: r.Kind, Size: r.Size, Day: r.Day, By: r.By}
	out.Untrusted.Name = r.Name
	return out
}

// skipReceipt is what a caller does about a paper it cannot add or see.
const skipReceipt = "skip this receipt and report it"

var tooLargeReceipt = badInput{"content", fmt.Sprintf("The receipt is too large: at most %d MiB. Send a smaller one, or "+skipReceipt+".", receipt.MaxReceiptBytes>>20)}

const sendRightFile = " Send the right file, or " + skipReceipt + "."

// receiptNext adds what to do next where the refusal of a receipt tool or of get_purchase does not say it: a
// purchase not reached, or a failure. gaveUp is how the caller ends the matter.
func receiptNext(err *error, gaveUp string) {
	var said withNext
	if *err == nil || errors.As(*err, &said) {
		return
	}
	switch problemOf(*err).Code {
	case model.ProblemNotFound, model.ProblemOutOfReach:
		*err = withNext{*err, "A pending purchase gets a new id once it is booked, so look for it again in a list; if it is not there, " + gaveUp + "."}
	case model.ProblemInternal:
		*err = withNext{*err, "Wait a minute and call once more; if that fails too, " + gaveUp + "."}
	}
}

// noReceipt refuses an id that is not one of the purchase's receipts.
var noReceipt = withNext{model.ErrNotFound, "This purchase has no receipt with that id. Look at get_purchase once for the ids it has; if the one meant is not there, it is gone, so do nothing more."}

func (t *tools) createReceiptLink(ctx context.Context, in linkIn) (_ any, _ string, err error) {
	defer receiptNext(&err, skipReceipt)
	cur, err := t.reached(ctx, in.PurchaseID)
	if err != nil {
		return nil, "", err
	}
	file, err := in.file()
	if err != nil {
		return nil, "", err
	}
	way, expires, err := t.links.Make(t.me.ID, in.PurchaseID, shopWhilePending(cur), shortened(in.Name), file)
	if errors.Is(err, drop.ErrTooMany) {
		return nil, "", tooMany{fmt.Sprintf("Too many receipt links are waiting for a file. Send nothing just to use one up: each ends by itself %d minutes after it was made at the latest. Wait for that and call once more; if that fails too, skip this receipt and report it.", int(drop.AppLife.Minutes()))}
	}
	if err != nil {
		return nil, "", err
	}
	u, err := url.Parse(way.URL)
	if err != nil {
		return nil, "", err
	}
	held := len(cur.Receipts)
	said, full := fmt.Sprintf("Link made; the purchase holds %s.", plural(held, "receipt")), ""
	if held >= model.MaxReceipts {
		said = fmt.Sprintf("The purchase is full: it takes %d receipts at most. A new file sent to this link is refused, and only one it holds already is answered as there. For a new paper, skip it and report it.", model.MaxReceipts)
		full = said + " "
	}
	how := "From a mail attachment: give the url whole to the mail connector's upload tool, if it has one. " +
		"This link has no command. For a file in your code sandbox: run wc -c <FILE and sha256sum FILE there, and call create_receipt_link again with size_bytes and sha256. "
	whenAttached := attachedWhen
	larger := "hand a larger mail attachment over all the same, as the connector may make it smaller, and where it is refused, skip it and report it"
	if file != nil {
		larger = "shrink a larger one first"
		how = fmt.Sprintf("From the file in your code sandbox: run %s with the file's path for FILE, before expires_at. The link takes exactly that file, once. The address alone, without the header, is refused. "+
			"If the command is blocked, the person has to add %s under Settings, Capabilities, Additional allowed domains; with nobody there, skip this receipt and report that. ", way.Command, u.Host)
		whenAttached = publicAttachedWhen
	}
	return receiptLink{
		Receipts: held, URL: way.URL, ExpiresAt: expires.UTC().Format(time.RFC3339),
		Instructions: full + fmt.Sprintf("Send the file as the raw body of one POST, with no form or sign-in. %s"+
			"It takes a JPEG, PNG or PDF of at most %d MiB, a picture at most %d pixels a side: %s. %s",
			how, receipt.MaxReceiptBytes>>20, receipt.MaxReceiptSide, larger, whenAttached),
	}, said, nil
}

type receiptIn struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Content    string `json:"content" jsonschema:"the receipt file, in base64"`
	Kind       string `json:"kind" jsonschema:"photo (a JPEG or PNG) or pdf"`
	Name       string `json:"name,omitempty" jsonschema:"a few words that tell this paper apart from the purchase's other receipts"`
}

type receiptAttached struct {
	PurchaseID   string `json:"purchase_id"`
	ReceiptID    int64  `json:"receipt_id"`
	Kind         string `json:"kind"`
	AlreadyThere bool   `json:"already_there"`
	Receipts     int    `json:"receipts"` // how many the purchase holds now
	Untrusted    struct {
		Name string `json:"name"`
	} `json:"untrusted"`
}

func (t *tools) attachReceipt(ctx context.Context, in receiptIn) (_ any, _ string, err error) {
	defer receiptNext(&err, skipReceipt)
	cur, err := t.reached(ctx, in.PurchaseID)
	if err != nil {
		return nil, "", err
	}
	if in.Kind != receipt.KindPhoto && in.Kind != receipt.KindPDF {
		return nil, "", badInput{"kind", "kind is photo or pdf."}
	}
	// The decoder skips line breaks, so they do not count towards the size.
	content := len(in.Content) - strings.Count(in.Content, "\n") - strings.Count(in.Content, "\r")
	if base64.StdEncoding.DecodedLen(content) > receipt.MaxReceiptBytes+2 {
		return nil, "", tooLargeReceipt
	}
	sent, err := base64.StdEncoding.DecodeString(in.Content)
	if err != nil || len(sent) == 0 {
		return nil, "", badInput{"content", "content is the receipt file in base64." + sendRightFile}
	}
	stored, err := checkedReceipt(ctx, in.Kind, sent)
	if err != nil {
		return nil, "", err
	}
	added, already, err := t.store.AddReceipt(ctx, in.PurchaseID, model.NewReceipt{
		Image: stored, Sent: sent, Name: in.Name, By: t.me.ID, Via: model.ReceiptViaClaude,
	})
	if errors.Is(err, model.ErrReceiptsFull) {
		return nil, "", tooMany{fmt.Sprintf("The purchase is full: it takes %d receipts at most. Skip this one and report it.", model.MaxReceipts)}
	}
	if err != nil {
		return nil, "", err
	}
	out := receiptAttached{PurchaseID: in.PurchaseID, ReceiptID: added.ID, Kind: added.Kind, AlreadyThere: already, Receipts: len(cur.Receipts)}
	out.Untrusted.Name = added.Name
	if already {
		return out, "It was on the purchase already, so nothing was added.", nil
	}
	out.Receipts++
	return out, "Receipt added.", nil
}

// checkedReceipt gives the bytes to keep: a photo redrawn, a PDF as sent. A file that is the other kind than
// claimed, or that is neither, is refused with a reason.
func checkedReceipt(ctx context.Context, kind string, sent []byte) ([]byte, error) {
	isPDF := bytes.HasPrefix(sent, []byte("%PDF-"))
	isPicture := receipt.Kind(sent) == receipt.KindPhoto || bytes.HasPrefix(sent, []byte("\x89PNG"))
	var stored []byte
	var err error
	switch {
	case kind == receipt.KindPhoto && isPDF:
		return nil, badInput{"kind", "This file is a PDF, not a photo: send it with kind pdf."}
	case kind == receipt.KindPDF && isPicture:
		return nil, badInput{"kind", "This file is a picture, not a PDF: send it with kind photo."}
	case kind == receipt.KindPDF && !isPDF:
		err = receipt.ErrBadPDF
	default:
		stored, err = receipt.CheckedContext(ctx, sent)
	}
	switch {
	case err == nil:
		return stored, nil
	case errors.Is(err, receipt.ErrTooLarge):
		return nil, tooLargeReceipt
	case errors.Is(err, receipt.ErrTooCostly):
		return nil, badInput{"content", "Opening this picture would take too much memory. Send a smaller copy, or " + skipReceipt + "."}
	case errors.Is(err, receipt.ErrBadPDF):
		return nil, badInput{"content", "The PDF is damaged or incomplete, so it was not attached." + sendRightFile}
	case errors.Is(err, receipt.ErrNotPicture):
		return nil, badInput{"content", "This is not a JPEG or PNG picture, so it was not attached." + sendRightFile}
	}
	return nil, err
}

type receiptRemoved struct {
	PurchaseID string      `json:"purchase_id"`
	Removed    receiptSeen `json:"removed"`
	Receipts   int         `json:"receipts"` // how many the purchase holds now
}

type removeIn struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	ReceiptID  int64  `json:"receipt_id" jsonschema:"the receipt's id, from get_purchase"`
}

func (t *tools) removeReceipt(ctx context.Context, in removeIn) (_ any, _ string, err error) {
	defer receiptNext(&err, "report that the receipt was not removed")
	cur, err := t.reached(ctx, in.PurchaseID)
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(cur.Receipts, func(r model.Receipt) bool { return r.ID == in.ReceiptID })
	if i < 0 {
		return nil, "", noReceipt
	}
	err = t.store.DeleteReceipt(ctx, in.PurchaseID, in.ReceiptID)
	if errors.Is(err, model.ErrNotFound) {
		return nil, "", noReceipt
	}
	if err != nil {
		return nil, "", err
	}
	out := receiptRemoved{PurchaseID: in.PurchaseID, Removed: seenReceipt(cur.Receipts[i]), Receipts: len(cur.Receipts) - 1}
	return out, "Receipt removed.", nil
}
