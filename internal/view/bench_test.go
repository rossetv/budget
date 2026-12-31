package view

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
)

// BenchmarkPages draws the two pages opened most over a made-up household whose database is about 15 MB: two
// years of 8000 entries, with what the bank sent kept beside each.
func BenchmarkPages(b *testing.B) {
	ctx := context.Background()
	now := time.Date(2027, 3, 3, 12, 0, 0, 0, time.UTC)
	dir := b.TempDir()
	st, err := store.Open(ctx, dir)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = st.Close() })
	st.SetClock(func() time.Time { return now })
	check := func(err error) {
		if err != nil {
			b.Fatal(err)
		}
	}
	me, err := st.Claim(ctx, "alex@example.com")
	check(err)
	hashes := []string{"main", "card", "aside"}
	session := model.Session{ID: "s", ValidUntil: now.AddDate(0, 3, 0)}
	for _, h := range hashes {
		session.Accounts = append(session.Accounts, model.Account{
			Hash: h, UID: h, Holder: "Alex Example", Name: h, Kind: model.AccountCurrent,
			IBAN: "IE00EXMP" + h, Currency: "EUR", State: model.AccountOpen,
		})
	}
	bank, err := st.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"}, session)
	check(err)
	check(st.Count(ctx, model.CountChoice{Accounts: hashes[:2]}, func(model.Ledger) model.Kept { return model.Kept{} }))
	l, err := st.Ledger(ctx)
	check(err)
	read := model.Read{Connection: bank, At: now}
	raw := []byte(`{"made_up":"` + strings.Repeat("x", 1700) + `"}`)
	for _, a := range l.Accounts {
		n := map[string]int{"main": 3500, "card": 3500, "aside": 1000}[a.Hash]
		entries := make([]model.Entry, n)
		for i := range entries {
			day := model.DateOf(now.AddDate(0, 0, -i*730/n))
			entries[i] = model.Entry{
				Account: a.Hash, Reference: fmt.Sprintf("%s-%d", a.Hash, i), Status: model.StatusBooked,
				Amount: model.Cents(100 + i%9000), Currency: "EUR", Kind: model.EntryCard,
				BookingDate: day, TransactionDate: day, Creditor: model.Party{Name: fmt.Sprintf("Shop %d", i%300)},
				Card: model.Card{Last4: "1234"}, Text: []string{"a made-up purchase", "somewhere"}, Raw: raw,
			}
		}
		read.Accounts = append(read.Accounts, model.AccountRead{
			Account: a.Hash, Ticks: a.Ticks, State: model.AccountOpen, Entries: entries,
			Balance: model.Balance{Amount: 100_000, Booked: true},
		})
	}
	_, err = st.SaveRead(ctx, read)
	check(err)
	info, err := os.Stat(filepath.Join(dir, "budget.db"))
	check(err)
	b.Logf("the database holds %d MB", info.Size()>>20)

	v := New(st, func() time.Time { return now })
	page := func(name string, draw func() (any, error)) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				out, err := draw()
				if err != nil {
					b.Fatal(err)
				}
				if _, err := json.Marshal(out); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	page("accounts", func() (any, error) { return v.Accounts(ctx, me) })
	page("period", func() (any, error) { return v.Period(ctx, me, 0) })
}
