package store

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func entry(reference, status string, amount model.Cents) model.Entry {
	return model.Entry{
		Account: shown, Reference: reference, Status: status, Amount: amount, Currency: "EUR",
		BookingDate: "2026-03-01", Creditor: model.Party{Name: "Corner Bakery"},
	}
}

func showing(t *testing.T, account string) *Store {
	t.Helper()
	s := open(t, t.TempDir())
	must(t, s.SetMain(t.Context(), account))
	return s
}

func read(t *testing.T, s *Store, entries ...model.Entry) {
	t.Helper()
	must(t, s.SaveRead(t.Context(), shown, model.Read{At: noon, Balance: 5000, Entries: entries}))
}

// brief lists the entries as reference, status and amount, which is what the tests below change.
func brief(t *testing.T, s *Store) []model.Entry {
	t.Helper()
	var list []model.Entry
	for _, e := range get[[]model.Entry](t)(s.Entries(t.Context(), shown)) {
		list = append(list, model.Entry{Reference: e.Reference, Status: e.Status, Amount: e.Amount})
	}
	return list
}

func TestReadingAgainUpdatesWithoutDoublesAndKeepsWhatTheBankNoLongerGives(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	read(t, s, entry("old", "BOOK", 100), entry("recent", "BOOK", 200))
	read(t, s, entry("recent", "BOOK", 250), entry("new", "BOOK", 300))
	equal(t, brief(t, s), []model.Entry{
		{Reference: "old", Status: "BOOK", Amount: 100},
		{Reference: "recent", Status: "BOOK", Amount: 250},
		{Reference: "new", Status: "BOOK", Amount: 300},
	})
}

func TestAPendingEntryThatCompletesIsOneBookedEntry(t *testing.T) {
	t.Parallel()
	done := []model.Entry{{Reference: "final", Status: "BOOK", Amount: 120}}
	for name, pending := range map[string]string{"same reference": "final", "another reference": "temporary", "no reference": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := showing(t, shown)
			read(t, s, entry(pending, "PDNG", 100))
			read(t, s, entry("final", "BOOK", 120))
			equal(t, brief(t, s), done)
		})
	}
}

func TestWhatIsNotBookedLastsUntilTheNextRead(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	read(t, s, entry("booked", "BOOK", 100), entry("gone", "PDNG", 200), entry("", "PDNG", 300), entry("refused", "RJCT", 400))
	if n := len(brief(t, s)); n != 4 {
		t.Fatalf("%d entries were stored, want 4", n)
	}
	read(t, s)
	equal(t, brief(t, s), []model.Entry{{Reference: "booked", Status: "BOOK", Amount: 100}})
}

func TestPendingEntriesWithoutAReferenceAreNeverMatched(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	twice := []model.Entry{{Status: "PDNG", Amount: 350}, {Status: "PDNG", Amount: 350}}
	for range 2 {
		read(t, s, entry("", "PDNG", 350), entry("", "PDNG", 350))
		equal(t, brief(t, s), twice)
	}
}

func TestABookedEntryNeverGoesBackToPending(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	read(t, s, entry("a", "BOOK", 100))
	read(t, s, entry("a", "PDNG", 90))
	read(t, s)
	equal(t, brief(t, s), []model.Entry{{Reference: "a", Status: "BOOK", Amount: 100}})
}

func TestOneReferenceOnTwoAccountsIsTwoEntries(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	out := entry("move", "BOOK", 60000)
	in := out
	in.Account, in.Credit = other, true
	must(t, s.SaveRead(t.Context(), shown, model.Read{At: noon, Entries: []model.Entry{out}, Traces: []model.Trace{
		{Account: other, Reference: "move", Credit: true, Amount: 60000, Currency: "EUR", BookingDate: "2026-03-01"},
		{Account: "hash-third", Reference: "move", Amount: 70000, Currency: "USD", BookingDate: "2026-03-01"},
	}}))
	equal(t, len(get[[]model.Trace](t)(s.Traces(t.Context(), shown))), 2)

	must(t, s.SetMain(t.Context(), other))
	must(t, s.SaveRead(t.Context(), other, model.Read{At: noon, Entries: []model.Entry{in}}))
	equal(t, get[[]model.Entry](t)(s.Entries(t.Context(), shown)), []model.Entry{out})
	equal(t, get[[]model.Entry](t)(s.Entries(t.Context(), other)), []model.Entry{in})
}

func TestAnAccountShownEarlierKeepsItsEntriesAndIsTracedOnce(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	read(t, s, entry("earlier", "BOOK", 100), entry("both", "BOOK", 200), entry("unfinished", "PDNG", 300))
	must(t, s.SetMain(t.Context(), other))
	trace := func(reference string, amount model.Cents) model.Trace {
		return model.Trace{Account: shown, Reference: reference, Amount: amount, Currency: "EUR", BookingDate: "2026-03-01"}
	}
	third := trace("earlier", 100)
	third.Account = "hash-third"
	for range 2 {
		must(t, s.SaveRead(t.Context(), other, model.Read{At: noon, Traces: []model.Trace{trace("both", 200), trace("later", 400), trace("", 500), third}}))
	}
	equal(t, get[[]model.Trace](t)(s.Traces(t.Context(), other)), []model.Trace{trace("both", 200), trace("earlier", 100), trace("later", 400), third})
	equal(t, len(brief(t, s)), 3)
	equal(t, get[[]model.Trace](t)(s.Traces(t.Context(), shown)), []model.Trace{third})
}

func TestAReadThatFailsPartWayChangesNothing(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	read(t, s, entry("a", "BOOK", 100), entry("b", "PDNG", 200))
	entries, sync := brief(t, s), get[model.Sync](t)(s.Sync(t.Context()))

	elsewhere := entry("d", "BOOK", 400)
	elsewhere.Account = other
	for name, bad := range map[string]model.Entry{
		"a booked entry without a reference": entry("", "BOOK", 400),
		"an entry of another account":        elsewhere,
	} {
		err := s.SaveRead(t.Context(), shown, model.Read{
			At: noon.Add(time.Hour), Balance: 1, Entries: []model.Entry{entry("a", "BOOK", 150), entry("c", "BOOK", 300), bad},
			Traces: []model.Trace{{Account: other, Reference: "t"}},
		})
		if err == nil {
			t.Fatalf("%s was accepted", name)
		}
		equal(t, brief(t, s), entries)
		equal(t, get[model.Sync](t)(s.Sync(t.Context())), sync)
	}
}

func TestAReadThatEndsAfterAnotherAccountWasChosenLeavesNoMark(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	must(t, s.SetMain(t.Context(), other))
	err := s.SaveRead(t.Context(), shown, model.Read{At: noon, Balance: 5000, Entries: []model.Entry{entry("a", "BOOK", 100)}})
	wantErr(t, err, model.ErrNotShown)
	wantErr(t, s.SaveSync(t.Context(), shown, model.Sync{LastTry: noon, NextTry: noon.Add(time.Hour), Failures: 1}), model.ErrNotShown)
	equal(t, len(brief(t, s)), 0)
	equal(t, get[model.Sync](t)(s.Sync(t.Context())), model.Sync{})
}

func TestASavedReadEndsARowOfFailures(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	must(t, s.SaveSync(t.Context(), shown, model.Sync{LastTry: noon.Add(-time.Hour), NextTry: noon.Add(time.Hour), Failures: 3, Ended: true}))
	read(t, s)
	equal(t, get[model.Sync](t)(s.Sync(t.Context())), model.Sync{LastSuccess: noon, LastTry: noon, Balance: 5000})
}

func TestEveryFieldOfAnEntryIsKept(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	full := model.Entry{
		Account: shown, Reference: "full", Status: "BOOK", Credit: true, Amount: 1234, Currency: "EUR", Code: "CARD_PAYMENT",
		BookingDate: "2026-03-01", ValueDate: "2026-03-02",
		Creditor: model.Party{Name: "Corner Bakery", IBAN: "IE29AIBK93115212345678", OtherID: "creditor-id"},
		Debtor:   model.Party{Name: "Alex Example", IBAN: "DE89370400440532013000", OtherID: "debtor-id"},
		Card:     model.Card{Last4: "1111", Network: "visa"},
		Text:     []string{"two", "lines; 'quoted'"},
		Exchange: &model.Exchange{Currency: "GBP", Rate: "1.1500", InstructedCurrency: "EUR", InstructedAmount: "12.34"},
	}
	plain := model.Entry{Account: shown, Reference: "plain", Status: "BOOK", Currency: "EUR", BookingDate: "2026-03-02"}
	sent := full
	sent.Raw = json.RawMessage(`{ "a_field_nobody_knows": 1.10 }`)
	read(t, s, sent, plain)
	equal(t, get[[]model.Entry](t)(s.Entries(t.Context(), shown)), []model.Entry{full, plain})

	var raw []byte
	must(t, s.db.QueryRow(`SELECT raw FROM entries WHERE reference = 'full'`).Scan(&raw))
	equal(t, string(raw), string(sent.Raw))
}
