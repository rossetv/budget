package store

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func entry(reference, status string, amount model.Cents) model.Entry {
	return model.Entry{
		Account: main, Reference: reference, Status: status, Amount: amount, Currency: "EUR", Kind: model.EntryCard,
		BookingDate: "2026-03-01", Creditor: model.Party{Name: "Corner Bakery"}, Card: model.Card{Last4: "1111"},
	}
}

// traced is an entry of the left-out account that could be a transfer.
func traced(account, reference string, amount model.Cents) model.Entry {
	return model.Entry{
		Account: account, Reference: reference, Status: model.StatusBooked, Credit: true, Amount: amount, Currency: "EUR",
		Kind: model.EntryTransfer, BookingDate: "2026-03-01", Debtor: model.Party{Name: "Alex Example", IBAN: "IE00EXMP" + main},
	}
}

// read reads the bank with the given entries, whichever account they are of.
func read(t *testing.T, s *Store, connection int64, entries ...model.Entry) {
	t.Helper()
	must(t, noKeys(s.SaveRead(t.Context(), readOf(t, s, connection, entries...))))
}

func readOf(t *testing.T, s *Store, connection int64, entries ...model.Entry) model.Read {
	t.Helper()
	r := model.Read{Connection: connection, At: noon}
	for _, a := range ledger(t, s).Accounts {
		if a.Connection != connection {
			continue
		}
		ar := model.AccountRead{Account: a.Hash, Ticks: a.Ticks, State: model.AccountOpen, Entries: []model.Entry{}}
		if a.Counts {
			ar.Balance = model.Balance{Amount: 5000}
		}
		for _, e := range entries {
			if e.Account == a.Hash {
				ar.Entries = append(ar.Entries, e)
			}
		}
		r.Accounts = append(r.Accounts, ar)
	}
	return r
}

// brief lists the entries of Main as key, status and amount, which is what the tests below change.
func brief(t *testing.T, s *Store) []model.Entry {
	t.Helper()
	var list []model.Entry
	for _, e := range ledger(t, s).Entries {
		if e.Account == main {
			list = append(list, model.Entry{Key: e.Key, Status: e.Status, Amount: e.Amount})
		}
	}
	return list
}

func TestReadingAgainUpdatesWithoutDoublesAndKeepsWhatTheBankNoLongerGives(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("old", "BOOK", 100), entry("recent", "BOOK", 200))
	read(t, s, id, entry("recent", "BOOK", 250), entry("new", "BOOK", 300))
	equal(t, brief(t, s), []model.Entry{
		{Key: "old", Status: "BOOK", Amount: 100},
		{Key: "recent", Status: "BOOK", Amount: 250},
		{Key: "new", Status: "BOOK", Amount: 300},
	})
}

func TestAPendingEntryThatCompletesIsOneBookedEntry(t *testing.T) {
	t.Parallel()
	done := []model.Entry{{Key: "final", Status: "BOOK", Amount: 120}}
	for name, pending := range map[string]string{"same reference": "final", "another reference": "temporary", "no reference": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, entry(pending, "PDNG", 100))
			read(t, s, id, entry("final", "BOOK", 120))
			equal(t, brief(t, s), done)
			// Some banks list it both ways for a while.
			read(t, s, id, entry("final", "BOOK", 120), entry("final", "PDNG", 120))
			equal(t, brief(t, s), done)
		})
	}
}

func TestWhatIsNotBookedLastsUntilTheNextRead(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("booked", "BOOK", 100), entry("gone", "PDNG", 200), entry("", "PDNG", 300), entry("", "PDNG", 300), entry("refused", "RJCT", 400))
	if n := len(brief(t, s)); n != 5 {
		t.Fatalf("%d entries were stored, want 5", n)
	}
	read(t, s, id)
	equal(t, brief(t, s), []model.Entry{{Key: "booked", Status: "BOOK", Amount: 100}})
}

func TestABookedEntryNeverGoesBackToPending(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("a", "BOOK", 100))
	read(t, s, id, entry("a", "PDNG", 90))
	read(t, s, id)
	equal(t, brief(t, s), []model.Entry{{Key: "a", Status: "BOOK", Amount: 100}})
}

func keys(t *testing.T, s *Store) []string {
	t.Helper()
	var all []string
	for _, e := range brief(t, s) {
		all = append(all, e.Key)
	}
	slices.Sort(all)
	return all
}

func TestEntriesWithoutAReferenceAreKeptOnceByWhatTheyAre(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	coffee := func(day model.Date, shop string) model.Entry {
		e := entry("", "BOOK", 350)
		e.BookingDate, e.Creditor.Name = day, shop
		return e
	}
	a, b, c := coffee("2026-02-27", "Harbour Cafe"), coffee("2026-03-01", "Harbour Cafe"), coffee("2026-03-01", "Noodle House")
	read(t, s, id, a, b, c)
	shops := func() map[string]string {
		all := map[string]string{}
		for _, e := range ledger(t, s).Entries {
			all[e.Key] = e.Creditor.Name
		}
		return all
	}
	first := shops()
	equal(t, len(first), 3)

	// The next read starts later, lists the day's two the other way round, and calls one shop otherwise.
	c.Creditor.Name = "A NOODLE HOUSE"
	read(t, s, id, c, b)
	for key, shop := range first {
		if shop == "Noodle House" {
			first[key] = c.Creditor.Name
		}
	}
	equal(t, shops(), first)
}

func TestAReferenceGivenToTwoEntriesKeepsBoth(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	purchase := entry("shared", "BOOK", 1000)
	fee := entry("shared", "BOOK", 150)
	fee.Kind, fee.Card = model.EntryOther, model.Card{}
	read(t, s, id, purchase)
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}}, func(model.Ledger) model.Kept {
		return model.Kept{Moves: []model.Move{{Account: main, Key: "shared"}}}
	}))
	read(t, s, id, purchase)

	// The fee shows that the reference is not the purchase's alone.
	read(t, s, id, purchase, fee)
	read(t, s, id, fee, purchase)
	got := brief(t, s)
	equal(t, len(got), 2)
	for _, e := range got {
		if !strings.HasPrefix(e.Key, "shared/2026-03-01/") {
			t.Errorf("the key %s is not made of what the entry is", e.Key)
		}
	}
	moves := ledger(t, s).Kept.Moves
	if len(moves) != 1 || moves[0].Key == "shared" || !slices.ContainsFunc(got, func(e model.Entry) bool { return e.Key == moves[0].Key && e.Amount == 1000 }) {
		t.Errorf("the recognised move did not follow its entry: %+v", moves)
	}
}

func TestTheSameEntryTwiceInOneReadIsOne(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("a", "BOOK", 100), entry("a", "BOOK", 100))
	equal(t, len(brief(t, s)), 1)
}

func TestALeftOutAccountLeavesTracesWithNothingToTellWhoOrWhere(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	in := traced(savings, "", 60000)
	in.Text = []string{"Weekly money"}
	in.Credit, in.Debtor, in.Creditor = false, model.Party{}, model.Party{Name: "Robin Example", IBAN: "DE89370400440532013000"}
	in.TransactionDate = "2026-02-28"
	card := entry("card", "BOOK", 999)
	card.Account = savings
	pending := traced(savings, "later", 100)
	pending.Status = model.StatusPending
	read(t, s, id, in, card, pending, traced(savings, "own", 2000))

	got := ledger(t, s).Traces
	equal(t, len(got), 2)
	equal(t, got[0], model.Trace{
		Account: savings, Key: "/2026-03-01/-60000/EUR#1", Amount: 60000, Currency: "EUR", BookingDate: "2026-03-01", Day: "2026-02-28",
		Named: model.NamedSomeone, Other: model.MarkNumber(savings, "DE89 3704 0044 0532 0130 00"),
	})
	equal(t, got[1].Named, model.NamedOwner)
	equal(t, got[1].Other, model.MarkNumber(savings, "IE00EXMP"+main))

	var stored string
	must(t, s.db.QueryRow(`SELECT group_concat(account || key || reference || named || other) FROM traces`).Scan(&stored))
	for _, secret := range []string{"Robin", "DE89", "Weekly", "Corner", "1111"} {
		if strings.Contains(stored, secret) {
			t.Errorf("a trace holds %q", secret)
		}
	}
}

func TestAnUntickedAccountKeepsItsEntriesAndIsTracedOnce(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	move := traced(main, "move", 300)
	read(t, s, id, entry("earlier", "BOOK", 100), move)
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{savings}}, nothingKept))
	for range 2 {
		read(t, s, id, move, traced(main, "later", 400))
	}
	var traces []string
	for _, tr := range ledger(t, s).Traces {
		traces = append(traces, tr.Key)
	}
	equal(t, traces, []string{"later", "move"})

	// Ticked again, its purchases are back once it has been read, and what it left as traces only if the bank gives it.
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))
	equal(t, len(brief(t, s)), 0)
	read(t, s, id, move)
	equal(t, keys(t, s), []string{"earlier", "later", "move"})
}

func TestAnAccountTickedLaterKeepsTheKeysOfItsTraces(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	alike := func(card bool, name string) model.Entry {
		e := traced(savings, "", 500)
		e.Debtor.Name = name
		if card {
			e.Kind, e.Card = model.EntryCard, model.Card{Last4: "3333"}
		}
		return e
	}
	moveIn, purchase := alike(false, "Alex Example"), alike(true, "A Shop")
	read(t, s, id, purchase, moveIn)
	traceKey := ledger(t, s).Traces[0].Key

	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{savings}}, nothingKept))
	read(t, s, id, purchase, moveIn)
	for _, e := range ledger(t, s).Entries {
		if (e.Key == traceKey) != (e.Kind == model.EntryTransfer) {
			t.Errorf("the key of the trace went to another entry: %+v", e)
		}
	}
}

func TestAReadThatNoLongerFitsSavesNothing(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	other := get[int64](t)(s.SaveApproval(t.Context(), 0, sampleBank, approval("second", account(joint, "Joint", "EUR"))))
	read(t, s, id, entry("a", "BOOK", 100), entry("b", "PDNG", 200))
	before := ledger(t, s)

	late := readOf(t, s, id, entry("c", "BOOK", 300))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}}, nothingKept))
	wantErr(t, noKeys(s.SaveRead(t.Context(), late)), model.ErrNotShown)
	equal(t, ledger(t, s).Entries, before.Entries)
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))

	// Unticked and ticked again while it ran: the read may have covered only a recent stretch.
	late = readOf(t, s, id, entry("c", "BOOK", 300))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{savings}}, nothingKept))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))
	wantErr(t, noKeys(s.SaveRead(t.Context(), late)), model.ErrNotShown)
	read(t, s, id, entry("a", "BOOK", 100), entry("b", "PDNG", 200))
	before = ledger(t, s)

	wrong := readOf(t, s, id, entry("c", "BOOK", 300))
	wrong.Connection = other
	wantErr(t, noKeys(s.SaveRead(t.Context(), wrong)), model.ErrNotShown)

	elsewhere := entry("d", "BOOK", 400)
	elsewhere.Account = savings
	broken := readOf(t, s, id, entry("c", "BOOK", 300))
	broken.Accounts[0].Entries = append(broken.Accounts[0].Entries, elsewhere)
	if noKeys(s.SaveRead(t.Context(), broken)) == nil {
		t.Fatal("an entry of another account was accepted")
	}

	after := ledger(t, s)
	equal(t, after.Entries, before.Entries)
	equal(t, after.Connections, before.Connections)
}

func TestAnAccountThatCannotBeReadHoldsBackNoOther(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	must(t, s.SaveTry(t.Context(), id, model.Try{LastTry: noon.Add(-time.Hour), NextTry: noon.Add(time.Hour), Failures: 3, Ended: true}))
	r := readOf(t, s, id, entry("a", "BOOK", 100))
	r.Accounts[1].State = model.AccountUnreadable
	must(t, noKeys(s.SaveRead(t.Context(), r)))

	l := ledger(t, s)
	equal(t, l.Connections[0].Try, model.Try{LastTry: noon})
	equal(t, len(l.Entries), 1)
	equal(t, find(t, s, savings).State, model.AccountUnreadable)
	main := find(t, s, main)
	equal(t, main.LastRead, noon)
	equal(t, main.Balance, model.Balance{Amount: 5000})
}

func TestEveryFieldOfAnEntryIsKept(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	full := model.Entry{
		Account: main, Key: "full", Reference: "full", Status: "BOOK", Credit: true, Amount: 1234, Currency: "EUR", Kind: model.EntryCard,
		BookingDate: "2026-03-01", TransactionDate: "2026-02-28", ValueDate: "2026-03-02",
		Creditor: model.Party{Name: "Corner Bakery", IBAN: "IE29AIBK93115212345678", OtherID: "creditor-id"},
		Debtor:   model.Party{Name: "Alex Example", IBAN: "DE89370400440532013000", OtherID: "debtor-id"},
		Card:     model.Card{Last4: "1111", Network: "visa"},
		Text:     []string{"two", "lines; 'quoted'"},
		Exchange: &model.Exchange{Currency: "GBP", Rate: "1.1500", InstructedCurrency: "EUR", InstructedAmount: "12.34"},
	}
	plain := model.Entry{Account: main, Key: "plain", Reference: "plain", Status: "BOOK", Currency: "EUR", BookingDate: "2026-03-02"}
	sent := full
	sent.Raw = json.RawMessage(`{ "a_field_nobody_knows": 1.10 }`)
	read(t, s, id, sent, plain)
	equal(t, ledger(t, s).Entries, []model.Entry{full, plain})

	var raw []byte
	must(t, s.db.QueryRow(`SELECT raw FROM entries WHERE key = 'full'`).Scan(&raw))
	equal(t, string(raw), string(sent.Raw))
}

func TestAReferenceTheBankGivesAgainLaterIsAnotherEntry(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	rent := func(day model.Date) model.Entry {
		e := entry("RENT", "BOOK", 90000)
		e.BookingDate, e.Kind, e.Card = day, model.EntryTransfer, model.Card{}
		return e
	}
	read(t, s, id, rent("2026-01-05"))
	read(t, s, id, rent("2026-02-05"))
	var days []model.Date
	for _, e := range ledger(t, s).Entries {
		days = append(days, e.BookingDate)
	}
	equal(t, days, []model.Date{"2026-01-05", "2026-02-05"})
}

func TestAnEntryTheBankMovesToTheNextDayIsStillOne(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	first := entry("REF1", "BOOK", 4500)
	moved := first
	moved.BookingDate = "2026-03-02"
	read(t, s, id, first)
	read(t, s, id, moved)
	got := ledger(t, s).Entries
	equal(t, len(got), 1)
	equal(t, got[0].BookingDate, moved.BookingDate)
}

func TestTwoEntriesAlikeButForTheirShopAreTwo(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	other := entry("batch", "BOOK", 350)
	other.Creditor.Name = "Harbour Cafe"
	for range 2 {
		read(t, s, id, entry("batch", "BOOK", 350), other)
	}
	equal(t, len(brief(t, s)), 2)
}

func TestEntriesReadWithoutABalanceKeepTheBalanceAndItsTime(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	r := readOf(t, s, id)
	r.Accounts[0].NoBalance = true
	must(t, noKeys(s.SaveRead(t.Context(), r)))
	equal(t, find(t, s, main).InFigures(), false)

	read(t, s, id, entry("a", "BOOK", 100))
	later := readOf(t, s, id, entry("a", "BOOK", 100), entry("b", "BOOK", 200))
	later.At, later.Accounts[0].NoBalance, later.Accounts[0].Balance = noon.Add(time.Hour), true, model.Balance{}
	must(t, noKeys(s.SaveRead(t.Context(), later)))

	a := find(t, s, main)
	equal(t, a.Balance, model.Balance{Amount: 5000})
	equal(t, []time.Time{a.LastRead, a.BalanceRead}, []time.Time{noon.Add(time.Hour), noon})
	equal(t, len(brief(t, s)), 2)
}

// stored writes out the account's rows of a table.
func stored(t *testing.T, s *Store, table, account string) string {
	t.Helper()
	return rows(t, s.db, `SELECT key FROM `+table+` WHERE account = '`+account+`' ORDER BY key`)
}

func saved(account, reference, status string, day model.Date) model.Entry {
	e := traced(account, reference, 500)
	e.Status, e.BookingDate = status, day
	return e
}

func TestEntriesOfAnAccountThatDoesNotCountAreKeptWholeAndStayOutOfTheFigures(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	card := saved(savings, "card", model.StatusBooked, "2026-03-01")
	card.Kind, card.Card = model.EntryCard, model.Card{Last4: "3333"}
	fresh := get[[]model.EntryKey](t)(s.SaveRead(t.Context(), readOf(t, s, id, card, saved(savings, "waiting", model.StatusPending, "2026-03-01"))))
	equal(t, len(fresh), 0)
	equal(t, stored(t, s, "entries", savings), "card\npending/waiting/2026-03-01/+500/EUR#1\n")
	equal(t, len(ledger(t, s).Entries), 0)
	equal(t, len(ledger(t, s).Traces), 0)
}

func TestACatchUpReadTracesOnlyTheDaysAnOrdinaryReadCovers(t *testing.T) {
	t.Parallel()
	// The second is of an account ticked and unticked before it was read again.
	for name, forget := range map[string]string{"read before": "", "not read since a tick": `UPDATE accounts SET last_read = 0 WHERE counts = 0`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			leftover := saved(savings, "leftover", model.StatusBooked, "2025-12-01")
			read(t, s, id, leftover, saved(savings, "waiting", model.StatusPending, "2026-02-01"))
			// As an older version left an account that once counted: an entry with no trace.
			for _, q := range []string{`DELETE FROM traces`, `UPDATE accounts SET catch_up = 1 WHERE counts = 0`, forget} {
				_, err := s.db.Exec(q)
				must(t, err)
			}
			equal(t, len(ledger(t, s).Traces), 1)

			whole := []model.Entry{
				saved(savings, "before", model.StatusBooked, "2026-01-01"),      // older than an ordinary read reaches
				saved(savings, "by the hold", model.StatusBooked, "2026-01-20"), // reached for the waiting entry
				saved(savings, "recent", model.StatusBooked, "2026-03-01"),
			}
			for range 2 {
				read(t, s, id, whole...)
				equal(t, stored(t, s, "traces", savings), "by the hold\nleftover\nrecent\n")
				equal(t, len(ledger(t, s).Traces), 3)
				equal(t, find(t, s, savings).CatchUp, false)
			}
			equal(t, stored(t, s, "entries", savings), "before\nby the hold\nleftover\nrecent\n")
		})
	}
}

func TestAnAccountThatStartsToCountHandsOnWhatWasSavedWhileItDidNot(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	old := saved(savings, "old", model.StatusBooked, "2026-02-01")
	read(t, s, id, old, saved(savings, "new", model.StatusBooked, "2026-03-01"))
	both := []string{main, savings}
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: both, Confirmed: both}, nothingKept))

	fresh := get[[]model.EntryKey](t)(s.SaveRead(t.Context(), readOf(t, s, id, old)))
	equal(t, fresh, []model.EntryKey{{Account: savings, Key: "new"}, {Account: savings, Key: "old"}})
	equal(t, len(get[[]model.EntryKey](t)(s.SaveRead(t.Context(), readOf(t, s, id, old)))), 0)
}

const creditCard = "hash-card"

// onTheCard is a booked purchase on the card, or money back to it where the amount is below zero.
func onTheCard(reference string, amount model.Cents) model.Entry {
	e := entry(reference, model.StatusBooked, max(amount, -amount))
	e.Account, e.Credit = creditCard, amount < 0
	return e
}

// cardRead is one read of the card: the balance the bank gave, whether it is a booked one, and the entries.
type cardRead struct {
	balance   model.Cents
	available bool
	entries   []model.Entry
	noBalance bool
	noEntries bool
}

// withCard is connected with a card, or whatever kind is given, that does not count.
func withCard(t *testing.T, kind model.AccountKind) (*Store, int64) {
	t.Helper()
	s := open(t, t.TempDir())
	c := account(creditCard, "Card", "EUR")
	c.Kind = kind
	id := get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval", account(main, "Main", "EUR"), c)))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))
	return s, id
}

func readCard(t *testing.T, s *Store, connection int64, reads ...cardRead) {
	t.Helper()
	for _, r := range reads {
		a := find(t, s, creditCard)
		at := noon
		if !a.ShownRead.IsZero() || !a.LastRead.IsZero() {
			at = slices.MaxFunc([]time.Time{a.ShownRead, a.LastRead}, time.Time.Compare).Add(time.Hour)
		}
		must(t, noKeys(s.SaveRead(t.Context(), model.Read{Connection: connection, At: at, Accounts: []model.AccountRead{{
			Account: creditCard, Ticks: a.Ticks, State: model.AccountOpen, Entries: r.entries,
			Balance: model.Balance{Amount: r.balance, Booked: !r.available}, NoBalance: r.noBalance, NoEntries: r.noEntries,
		}}})))
	}
}

func owedStored(t *testing.T, s *Store) (sign int) {
	t.Helper()
	must(t, s.db.QueryRow(`SELECT owed_sign FROM accounts WHERE hash = ?`, creditCard).Scan(&sign))
	return sign
}

func TestWhichSignIsOwedOnACardIsLearntOnlyFromACleanMove(t *testing.T) {
	t.Parallel()
	bought, again := onTheCard("bought", 3000), onTheCard("again", 3000)
	back := onTheCard("back", -3000)
	waiting := onTheCard("bought", 3000)
	waiting.Status = model.StatusPending
	abroad := bought
	abroad.Currency = "GBP"
	bigger, more := onTheCard("bigger", 5000), onTheCard("more", 5000)
	double := onTheCard("double", 6000)
	longAgo, lately := onTheCard("long ago", -700), onTheCard("lately", -700)
	longAgo.BookingDate, lately.BookingDate = "2026-02-01", "2026-02-25"
	owes := func(balance model.Cents, entries ...model.Entry) cardRead {
		return cardRead{balance: balance, entries: entries}
	}

	// want is what is stored: 1 or -1 after one move, which is not yet believed, and 2 or -2 after two that agree.
	for name, c := range map[string]struct {
		reads []cardRead
		want  int
	}{
		"a minus that grows with a purchase":   {[]cardRead{owes(-10000), owes(-13000, bought)}, -1},
		"a minus that shrinks with money back": {[]cardRead{owes(-10000), owes(-7000, back)}, -1},
		"a plus that grows with a purchase":    {[]cardRead{owes(10000), owes(13000, bought)}, 1},
		"a plus that shrinks with money back":  {[]cardRead{owes(10000), owes(7000, back)}, 1},
		"only what the read added counts":      {[]cardRead{owes(-10000, bought), owes(-13000, bought, again)}, -1},
		"a waiting purchase that books":        {[]cardRead{owes(-10000, waiting), owes(-13000, bought)}, -1},
		"two moves that agree on a minus":      {[]cardRead{owes(-10000), owes(-13000, bought), owes(-18000, bought, more)}, -2},
		"two moves that agree on a plus":       {[]cardRead{owes(10000), owes(13000, bought), owes(18000, bought, more)}, 2},
		"a third that agrees":                  {[]cardRead{owes(-10000), owes(-13000, bought), owes(-18000, bought, more), owes(-21000, bought, more, again)}, -2},
		"money the other way long before":      {[]cardRead{owes(-10000, longAgo), owes(-13000, longAgo, bought)}, -1},
		"money the other way days before":      {[]cardRead{owes(-10000, lately), owes(-13000, lately, bought)}, 0},
		// Credit is left on the card, and the balance shows each entry a read late.
		"money back and the same spent, late": {[]cardRead{owes(10000), owes(10000, back), owes(13000, back, again),
			owes(13000, back, again), owes(10000, back, again, bought)}, 0},
		"two such pairs of different sums": {[]cardRead{owes(10000), owes(10000, back), owes(13000, back, again),
			owes(10000, back, again), owes(10000, back, again, onTheCard("returned", -5000)),
			owes(15000, back, again, onTheCard("returned", -5000), bigger)}, 0},
		"money both ways in one read, half of it late": {[]cardRead{owes(10000), owes(13000, back, double)}, 0},
		"a plus that falls with a purchase":            {[]cardRead{owes(10000), owes(7000, bought)}, 0},
		"a minus that shrinks with a purchase":         {[]cardRead{owes(-10000), owes(-7000, bought)}, 0},
		"from nothing":                                 {[]cardRead{owes(0), owes(3000, bought)}, 0},
		// The money back shows in the balance a read after its entry, just as the same sum is spent.
		"a balance a day late":   {[]cardRead{owes(-10000), owes(-10000, back), owes(-7000, back, again)}, 0},
		"another amount":         {[]cardRead{owes(-10000), owes(-12000, bought)}, 0},
		"no move":                {[]cardRead{owes(-10000), owes(-10000, bought, back)}, 0},
		"an available balance":   {[]cardRead{{balance: -10000, available: true}, {balance: -13000, available: true, entries: []model.Entry{bought}}}, 0},
		"an available one first": {[]cardRead{{balance: -10000, available: true}, owes(-13000, bought)}, 0},
		"an available one after": {[]cardRead{owes(-10000), {balance: -13000, available: true, entries: []model.Entry{bought}}}, 0},
		"only pending entries":   {[]cardRead{owes(-10000), owes(-13000, waiting)}, 0},
		// The nothing that stands for it would look like the whole debt paid off.
		"a balance not read": {[]cardRead{owes(-3000), {entries: []model.Entry{back}, noBalance: true}}, 0},
		"another currency":   {[]cardRead{owes(-10000), owes(-13000, abroad)}, 0},
		// The balances must be the ones that came with the entries, or the move and the entries are of different spans.
		"entries read without a balance between": {[]cardRead{owes(-10000), {entries: []model.Entry{bought}, noBalance: true},
			owes(-13000, bought, again)}, 0},
		"a balance read without entries between": {[]cardRead{owes(-10000), {balance: -10000, noEntries: true}, owes(-13000, bought)}, 0},
		"a move against the one before": {[]cardRead{owes(-10000), owes(-13000, bought), owes(10000, bought),
			owes(13000, bought, again)}, 0},
		"a move against two that agreed": {[]cardRead{owes(-10000), owes(-13000, bought), owes(-18000, bought, more), owes(10000, bought, more),
			owes(13000, bought, more, again)}, 0},
		"an unclean move seen later": {[]cardRead{owes(-10000), owes(-13000, bought), owes(-10000, bought, again)}, -1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := withCard(t, model.AccountCard)
			readCard(t, s, id, c.reads...)
			equal(t, owedStored(t, s), c.want)
			// Only two that agree are believed.
			equal(t, find(t, s, creditCard).OwedSign, c.want/2)
		})
	}
}

func TestWhichSignIsOwedIsLearntForACardAlone(t *testing.T) {
	t.Parallel()
	for _, kind := range []model.AccountKind{model.AccountCurrent, model.AccountLoan, model.AccountOther} {
		s, id := withCard(t, kind)
		readCard(t, s, id, cardRead{balance: -10000}, cardRead{balance: -13000, entries: []model.Entry{onTheCard("bought", 3000)}})
		equal(t, owedStored(t, s), 0)
	}
	// Nor for a card that holds several currencies.
	s, id := withCard(t, model.AccountCard)
	_, err := s.db.Exec(`UPDATE accounts SET currency = ''`)
	must(t, err)
	bought := onTheCard("bought", 3000)
	bought.Currency = ""
	readCard(t, s, id, cardRead{balance: -10000}, cardRead{balance: -13000, entries: []model.Entry{bought}})
	equal(t, owedStored(t, s), 0)
}

func TestTickingACardForgetsItsBalanceAndNotWhichSignIsOwed(t *testing.T) {
	t.Parallel()
	s, id := withCard(t, model.AccountCard)
	bought := onTheCard("bought", 3000)
	readCard(t, s, id, cardRead{balance: -10000}, cardRead{balance: -13000, entries: []model.Entry{bought}},
		cardRead{balance: -18000, entries: []model.Entry{bought, onTheCard("more", 5000)}})
	both := []string{main, creditCard}
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: both, Confirmed: both}, nothingKept))

	c := find(t, s, creditCard)
	equal(t, c.ShownRead.IsZero(), true)
	equal(t, c.OwedSign, -1)
}
