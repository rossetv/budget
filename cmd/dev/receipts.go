package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/color" //nolint:misspell // standard library package name
	"image/jpeg"
	"path/filepath"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

// sampleReceipt is a receipt of the sample: a PDF of about so many KB, or a photo where kb is none.
type sampleReceipt struct {
	name  string
	kb    int
	email string
	via   string
}

// severalReceipts is the week of purchases, with one receipt on some, several on others and ten on one.
func severalReceipts(ctx context.Context, h *household) error {
	if err := now(purchases)(ctx, h); err != nil {
		return err
	}
	claude := func(name string, kb int) sampleReceipt { return sampleReceipt{name, kb, alex, model.ReceiptViaClaude} }
	person := func(email, name string, kb int) sampleReceipt {
		return sampleReceipt{name, kb, email, model.ReceiptViaPerson}
	}
	ten := []sampleReceipt{
		claude("Order confirmation", 48), claude("Delivery and fees", 31), person(alex, "Photo", 0),
		person(sam, "Warranty", 112), claude("Invoice", 64), person(sam, "Packing slip", 22),
		claude("Credit note", 18), person(alex, "Delivery note", 27), claude("Card slip", 12), person(alex, "Returns label", 40),
	}
	for merchant, receipts := range map[string][]sampleReceipt{
		"Pantry Lane":       {person(alex, "Photo", 0)},
		"Copper Kettle Inn": {claude("Order confirmation", 48), claude("Delivery and fees", 31)},
		"City Trams":        {person(sam, "Ticket", 36), person(sam, "Photo", 0), person(sam, "Seat booking", 54)},
		"Corner Grocer":     ten,
	} {
		id, err := h.latestAt(ctx, merchant)
		if err != nil {
			return err
		}
		for _, r := range receipts {
			if _, err := h.addSample(ctx, id, r); err != nil {
				return err
			}
		}
	}
	return h.addUnnoted(ctx, "Harbour Cafe")
}

// addUnnoted gives a purchase a receipt of which nobody noted who added it or when, as one kept by an earlier
// version of the app is. The store cannot make one, so the row is changed beside it.
func (h *household) addUnnoted(ctx context.Context, merchant string) error {
	id, err := h.latestAt(ctx, merchant)
	if err != nil {
		return err
	}
	added, err := h.addSample(ctx, id, sampleReceipt{name: "Receipt", email: alex})
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(h.dir, "budget.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE receipts SET added_at = '', added_by = NULL, via = '' WHERE id = ?`, added.ID)
	return errors.Join(err, db.Close())
}

func (h *household) addSample(ctx context.Context, purchase string, r sampleReceipt) (model.StoredReceipt, error) {
	by, err := h.store.PersonByEmail(ctx, r.email)
	if err != nil {
		return model.StoredReceipt{}, err
	}
	data := receiptPhoto()
	if r.kb > 0 {
		// Padded to its size with a comment, and with its name so that no two are the same file.
		data = fmt.Appendf(nil, "%%PDF-1.4\n%% %s\n%%%s\n%%%%EOF\n", r.name, strings.Repeat("-", r.kb*1024))
	}
	added, _, err := h.store.AddReceipt(ctx, purchase,
		model.NewReceipt{Image: data, Name: r.name, By: by.ID, Via: r.via, At: h.clock.now()})
	return added, err
}

// latestAt is the id of the newest purchase at a merchant.
func (h *household) latestAt(ctx context.Context, merchant string) (string, error) {
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return "", err
	}
	var id string
	var latest model.Date
	for _, e := range l.Entries {
		if model.MerchantOf(e, l.Accounts) == merchant && !e.Credit && e.Day() >= latest {
			id, latest = e.ID(), e.Day()
		}
	}
	if id == "" {
		return "", fmt.Errorf("no purchase at %s", merchant)
	}
	return id, nil
}

// receiptPhoto is a small picture of a till slip: pale paper with a few dark lines.
func receiptPhoto() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 600, 900))
	paper, ink := color.RGBA{244, 240, 228, 255}, color.RGBA{50, 48, 44, 255} //nolint:misspell // standard library type
	for y := range 900 {
		for x := range 600 {
			img.Set(x, y, paper)
		}
	}
	for line := range 14 {
		y, width := 120+line*46, 200+line*37%300
		for dy := range 8 {
			for x := 90; x < 90+width; x++ {
				img.Set(x, y+dy, ink)
			}
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 70}); err != nil {
		panic(err)
	}
	return out.Bytes()
}
