package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
)

func (t *tools) noteWrites(s *sdk.Server) {
	write(s, "set_purchase_note", fmt.Sprintf("Set the household's note on one purchase, by its id from a list, or clear it with an empty note. A note is one line of at most %d characters. The answer gives the note before and after.", model.MaxNote)+shared, false, t.setNote)
	write(s, "attach_receipt", fmt.Sprintf("Attach a receipt to one purchase, by its id from a list, replacing the one it has. content is the file in base64, kind is photo (JPEG or PNG) or pdf, and it may weigh at most %d MiB. The answer says whether the purchase had a receipt, and of what kind, and the kind it has now.", receipt.MaxReceiptBytes>>20)+shared, true, t.attachReceipt)
	write(s, "remove_receipt", "Remove the receipt from one purchase, by its id from a list. The answer says whether it had one, and of what kind."+shared, true, t.removeReceipt)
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

// reached gives the purchase as this person sees it, or model.ErrNotFound for one that does not exist or is out of reach.
func (t *tools) reached(ctx context.Context, id string) (model.Purchase, error) {
	if id == "" || len(id) > 200 {
		return model.Purchase{}, badInput{"purchase_id", "purchase_id is the id of a purchase, from a list of purchases."}
	}
	found, err := t.view.PurchasesByID(ctx, t.me, []string{id})
	if err != nil {
		return model.Purchase{}, err
	}
	if len(found) == 0 || found[0].Found == nil {
		return model.Purchase{}, model.ErrNotFound
	}
	return found[0].Found.Purchase, nil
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
	case kind == receipt.KindPDF:
		stored, err = sent, receipt.CheckPDF(sent)
	default:
		stored, err = receipt.Redraw(sent)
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
