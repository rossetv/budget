package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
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

// sendFile shows the status as well, since a sign-in page in front of the app answers with a redirect and no text.
func sendFile(address string) string {
	return `curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST --data-binary @FILE '` + address + `'`
}

const attachedWhen = "The receipt is attached only when the answer is this app's JSON with purchase_id. JSON with error is the app's refusal, and says what to do next. " +
	"Anything else, such as a redirect or a web page, came from something in front of the app: look with get_purchase for hasReceipt, and if it is false try once more at most, then skip this receipt and report it. "

func (t *tools) noteWrites(s *sdk.Server) {
	write(s, "set_purchase_note", fmt.Sprintf("Set the household's note on one purchase, by its id from a list, or clear it with an empty note. A note is one line of at most %d characters. The answer gives the note before and after.", model.MaxNote)+shared+privateToo, false, t.setNote)
	// Making a link changes nothing, but the file sent to it can replace a receipt for good with no other call to
	// warn of it, so it is marked destructive as attach_receipt is.
	write(s, "create_receipt_link", fmt.Sprintf("Get a one-time link to put a receipt on one purchase, by its id from a list. Use it for any real file (a photo, a PDF, a mail attachment): the file goes straight to the app, never as text through a call. "+
		"Look at hasReceipt first (list_purchases shows it for many purchases at once, get_purchase for one) and ask for a link only where it is false, unless a receipt is to be replaced. "+
		"Each receipt needs a link of its own; make it just before sending, as it ends after %d minutes, or once you make a newer one for the same purchase. "+
		"From a mail attachment, pass the url to the mail connector's upload tool, if it has one. From a file in your code sandbox, run %s with the file's path for FILE; if that is blocked, the person adds this site's host under Settings, Capabilities, Additional allowed domains. "+
		"It takes a JPEG, PNG or PDF of at most %d MiB, a picture at most %d pixels a side. "+
		"has_receipt true means the purchase has a receipt already, which a file sent to the link replaces for good: send one only if that is wanted. "+
		"To check whether a file arrived, look at hasReceipt and receiptKind (photo or pdf) there again. "+
		attachedWhen+"The receipt is shared by the whole household.",
		int(drop.Life.Minutes()), sendFile("<url>"), receipt.MaxReceiptBytes>>20, receipt.MaxReceiptSide)+privateToo, true, t.createReceiptLink)
	write(s, "attach_receipt", fmt.Sprintf("Only for a tiny receipt you already hold in base64: for any real file use create_receipt_link, as base64 in a call is slow and easily cut short. Attaches it to one purchase, by its id from a list, replacing the one it has. content is the file in base64, kind is photo (JPEG or PNG) or pdf, and it may weigh at most %d MiB. The answer says whether the purchase had a receipt, and of what kind, and the kind it has now.", receipt.MaxReceiptBytes>>20)+shared+privateToo, true, t.attachReceipt)
	write(s, "remove_receipt", "Remove the receipt from one purchase, by its id from a list. The answer says whether it had one, and of what kind."+shared+privateToo, true, t.removeReceipt)
}

type noteIn struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Note       string `json:"note" jsonschema:"the note, one line; empty clears it"`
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
	return func(ctx context.Context, person int64, purchase string) error {
		all, err := people(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(p model.Person) bool { return p.ID == person })
		if i < 0 {
			return model.ErrNotFound
		}
		ctx = model.WithTimeZone(ctx, model.EffectiveTimeZone(all[i].TimeZone, ctx))
		_, err = (&tools{view: v, me: all[i]}).reached(ctx, purchase)
		if err != nil && problemOf(err).Code != model.ProblemInternal {
			err = model.ErrNotFound
		}
		return err
	}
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
	if err := t.store.SetNote(ctx, in.PurchaseID, note); err != nil {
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
	HasReceipt   bool   `json:"has_receipt"`  // the purchase has one now, which a file sent to the link replaces
	ReceiptKind  string `json:"receipt_kind"` // photo or pdf; empty when none or not known
	URL          string `json:"url"`
	ExpiresAt    string `json:"expires_at"`
	Instructions string `json:"instructions"`
}

func (t *tools) createReceiptLink(ctx context.Context, in idOnly) (any, string, error) {
	cur, err := t.reached(ctx, in.PurchaseID)
	if err != nil {
		switch problemOf(err).Code {
		case model.ProblemNotFound, model.ProblemOutOfReach:
			err = withNext{err, "A pending purchase gets a new id once it is booked, so look for it again in a list; if it is not there, skip this receipt and report it."}
		case model.ProblemInternal:
			err = withNext{err, "Wait a minute and call once more; if that fails too, skip this receipt and report it."}
		}
		return nil, "", err
	}
	address, expires, err := t.links.Make(t.me.ID, in.PurchaseID, view.ReceiptVersion(cur.Receipt))
	if errors.Is(err, drop.ErrTooMany) {
		return nil, "", tooMany{fmt.Sprintf("Too many receipt links are waiting for a file. Send nothing just to use one up: each ends by itself %d minutes after it was made. Wait for that and call once more; if that fails too, skip this receipt and report it.", int(drop.Life.Minutes()))}
	}
	if err != nil {
		return nil, "", err
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, "", err
	}
	said, has := "Link made; the purchase has no receipt yet.", ""
	if cur.Receipt != "" {
		said = "This purchase already has a receipt, which a file sent to this link replaces for good. Unless that is wanted, send nothing and go on: an unused link ends by itself."
		has = said + " "
	}
	return receiptLink{
		HasReceipt: cur.Receipt != "", ReceiptKind: cur.ReceiptKind, URL: address, ExpiresAt: expires.UTC().Format(time.RFC3339),
		Instructions: has + fmt.Sprintf("Send the file as the raw body of one POST to the url, with no form, sign-in or headers. "+
			"From a mail attachment: give the url to the mail connector's upload tool, if it has one. "+
			"From a file in your code sandbox: run %s with the file's path for FILE. "+
			"If that is blocked, the person has to add %s under Settings, Capabilities, Additional allowed domains; with nobody there, skip this receipt and report that. "+
			"It takes a JPEG, PNG or PDF of at most %d MiB, a picture at most %d pixels a side: shrink a larger one first. "+
			attachedWhen+"If no answer came, do the same.",
			sendFile(address), u.Host, receipt.MaxReceiptBytes>>20, receipt.MaxReceiptSide),
	}, said, nil
}

type receiptIn struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Content    string `json:"content" jsonschema:"the receipt file, in base64"`
	Kind       string `json:"kind" jsonschema:"photo (a JPEG or PNG) or pdf"`
}

type receiptState struct {
	HadReceipt bool   `json:"hadReceipt"`
	Kind       string `json:"kind"` // photo or pdf; empty when none or not known
}

type receiptAttached struct {
	PurchaseID string       `json:"purchase_id"`
	Before     receiptState `json:"before"`
	After      receiptState `json:"after"`
}

func (t *tools) attachReceipt(ctx context.Context, in receiptIn) (any, string, error) {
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
		return nil, "", badInput{"content", fmt.Sprintf("The receipt is too large: at most %d MiB.", receipt.MaxReceiptBytes>>20)}
	}
	sent, err := base64.StdEncoding.DecodeString(in.Content)
	if err != nil || len(sent) == 0 {
		return nil, "", badInput{"content", "content is the receipt file in base64."}
	}
	stored, err := checkedReceipt(in.Kind, sent)
	if err != nil {
		return nil, "", err
	}
	if _, err := t.store.SetReceipt(ctx, in.PurchaseID, stored); err != nil {
		return nil, "", err
	}
	out := receiptAttached{
		PurchaseID: in.PurchaseID,
		Before:     receiptState{cur.Receipt != "", cur.ReceiptKind},
		After:      receiptState{true, receipt.Kind(stored)},
	}
	said := "Receipt attached."
	if out.Before.HadReceipt {
		said = "Receipt attached, replacing the one it had."
	}
	return out, said, nil
}

// checkedReceipt gives the bytes to keep: a photo redrawn, a PDF as sent. A file that is the other kind than
// claimed, or that is neither, is refused with a reason.
func checkedReceipt(kind string, sent []byte) ([]byte, error) {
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
		stored, err = receipt.Checked(sent)
	}
	switch {
	case err == nil:
		return stored, nil
	case errors.Is(err, receipt.ErrTooLarge):
		return nil, badInput{"content", fmt.Sprintf("The receipt is too large: at most %d MiB.", receipt.MaxReceiptBytes>>20)}
	case errors.Is(err, receipt.ErrBadPDF):
		return nil, badInput{"content", "The PDF is damaged or incomplete, so it was not attached."}
	case errors.Is(err, receipt.ErrNotPicture):
		return nil, badInput{"content", "This is not a JPEG or PNG picture, so it was not attached."}
	}
	return nil, err
}

type receiptRemoved struct {
	PurchaseID string       `json:"purchase_id"`
	Before     receiptState `json:"before"`
}

type idOnly struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
}

func (t *tools) removeReceipt(ctx context.Context, in idOnly) (any, string, error) {
	cur, err := t.reached(ctx, in.PurchaseID)
	if err != nil {
		return nil, "", err
	}
	if err := t.store.RemoveReceipt(ctx, in.PurchaseID); err != nil {
		return nil, "", err
	}
	out := receiptRemoved{PurchaseID: in.PurchaseID, Before: receiptState{cur.Receipt != "", cur.ReceiptKind}}
	if !out.Before.HadReceipt {
		return out, "It had no receipt.", nil
	}
	return out, "Receipt removed.", nil
}
