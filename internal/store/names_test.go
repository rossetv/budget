package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// given is what a person chose for an account.
func given(t *testing.T, s *Store, hash string) string {
	t.Helper()
	a := find(t, s, hash)
	return a.Given + "/" + a.Icon
}

// pending is a hold of Main of this day.
func pending(reference string, day model.Date) model.Entry {
	e := entry(reference, model.StatusPending, 100)
	e.BookingDate = day
	return e
}

func TestAReadWithNoEntriesChangesTheShownBalanceAndNothingTheBudgetUses(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("a", model.StatusBooked, 100), pending("hold", "2026-03-01"))
	_, err := s.db.Exec(`INSERT INTO notes (account, key, text) SELECT account, key, 'a note' FROM entries WHERE status = 'PDNG'`)
	must(t, err)
	before := ledger(t, s)

	later := readOf(t, s, id)
	later.At = noon.Add(time.Hour)
	r := &later.Accounts[0]
	r.NoEntries, r.FullRefused, r.Balance = true, true, model.Balance{Amount: 7000, Booked: true}
	must(t, noKeys(s.SaveRead(t.Context(), later)))

	want := before
	want.Accounts[0].Shown, want.Accounts[0].ShownRead = r.Balance, later.At
	got := ledger(t, s)
	equal(t, got.Accounts[0], want.Accounts[0])
	equal(t, got.Entries, want.Entries)
	equal(t, rows(t, s.db, `SELECT text FROM notes`), "a note\n")
}

func TestAReadWithNeitherEntriesNorABalanceLeavesTheShownOneUnknown(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	r := readOf(t, s, id)
	r.Accounts[0].NoEntries, r.Accounts[0].NoBalance = true, true
	must(t, noKeys(s.SaveRead(t.Context(), r)))
	a := find(t, s, main)
	equal(t, []time.Time{a.ShownRead, a.LastRead, a.BalanceRead}, []time.Time{{}, {}, {}})
}

func TestAWholeReadSetsBothBalancesAndOneWithNoBalanceNeither(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id)
	later := readOf(t, s, id)
	later.At, later.Accounts[0].NoBalance, later.Accounts[0].Balance = noon.Add(time.Hour), true, model.Balance{}
	must(t, noKeys(s.SaveRead(t.Context(), later)))
	a := find(t, s, main)
	equal(t, []model.Balance{a.Balance, a.Shown}, []model.Balance{{Amount: 5000}, {Amount: 5000}})
	equal(t, []time.Time{a.BalanceRead, a.ShownRead}, []time.Time{noon, noon})
}

func TestAReadOfRecentDaysKeepsOlderPendingEntriesAndDropsNewerOnesNoLongerGiven(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, pending("old", "2025-10-01"), pending("first day", "2025-12-01"), pending("recent", "2026-03-01"))
	for _, q := range []string{
		`INSERT INTO notes (account, key, text) SELECT account, key, reference FROM entries`,
		`INSERT INTO entry_categories (account, key, category) SELECT account, key, 2 FROM entries`,
	} {
		_, err := s.db.Exec(q)
		must(t, err)
	}
	r := readOf(t, s, id)
	r.Accounts[0].From = "2025-12-01"
	must(t, noKeys(s.SaveRead(t.Context(), r)))

	equal(t, rows(t, s.db, `SELECT reference FROM entries`), "old\n")
	equal(t, rows(t, s.db, `SELECT text FROM notes`), "old\n")
	equal(t, rows(t, s.db, `SELECT count(*) FROM entry_categories`), "1\n")
}

func TestARefusedFullHistoryIsRememberedUntilTheApprovalIsRenewed(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	r := readOf(t, s, id)
	r.Accounts[0].FullRefused, r.Accounts[0].From = true, "2025-12-01"
	must(t, noKeys(s.SaveRead(t.Context(), r)))
	read(t, s, id)
	equal(t, find(t, s, main).FullRefused, true)

	get[int64](t)(s.SaveApproval(t.Context(), id, exampleBank, approval("renewed", account(main, "Main", "EUR"))))
	equal(t, find(t, s, main).FullRefused, false)
}

func TestAPurchaseBookedAcrossTheFirstDayReadIsOneEntryWithWhatTheHoldHad(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ reference, text, note string }{
		"same reference":                {reference: "r1", text: "Booked", note: "a note"},
		"same content and no reference": {note: "a note"},
		"nothing to hand over":          {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			hold := pending(c.reference, "2025-11-30")
			read(t, s, id, hold)
			if c.note != "" {
				must(t, s.SetNote(t.Context(), ledger(t, s).Entries[0].ID(), c.note))
			}
			booked := hold
			booked.Status, booked.BookingDate = model.StatusBooked, "2025-12-02"
			if c.text != "" {
				booked.Text = []string{c.text}
			}
			r := readOf(t, s, id, booked)
			r.Accounts[0].From = "2025-12-01"
			must(t, noKeys(s.SaveRead(t.Context(), r)))

			equal(t, rows(t, s.db, `SELECT booking_date FROM entries`), "2025-12-02\n")
			equal(t, rows(t, s.db, `SELECT n.text FROM notes n JOIN entries e USING (account, key)`), rows(t, s.db, `SELECT text FROM notes`))
			equal(t, rows(t, s.db, `SELECT count(*) FROM notes`) == "1\n", c.note != "")
		})
	}
}

func TestAPendingEntryBeforeTheFirstDayReadThatNothingMatchesKeepsItsThings(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	// The second is like the booked entry but further from the first day read than a booking takes.
	far := pending("", "2025-11-20")
	near := pending("near", "2025-11-30")
	near.Amount = 900
	read(t, s, id, far, near)
	for _, q := range []string{
		`INSERT INTO notes (account, key, text) SELECT account, key, booking_date FROM entries`,
		`INSERT INTO entry_categories (account, key, category) SELECT account, key, 2 FROM entries`,
	} {
		_, err := s.db.Exec(q)
		must(t, err)
	}
	booked := entry("", model.StatusBooked, 100)
	booked.BookingDate = "2025-12-01"
	r := readOf(t, s, id, booked)
	r.Accounts[0].From = "2025-12-01"
	must(t, noKeys(s.SaveRead(t.Context(), r)))

	equal(t, rows(t, s.db, `SELECT booking_date FROM entries ORDER BY booking_date`), "2025-11-20\n2025-11-30\n2025-12-01\n")
	equal(t, rows(t, s.db, `SELECT e.booking_date, n.text, c.category FROM entries e JOIN notes n USING (account, key)
		JOIN entry_categories c USING (account, key) ORDER BY 1`), "2025-11-20 2025-11-20 2\n2025-11-30 2025-11-30 2\n")
}

func TestRenewingAfterARefusedHistoryAsksForEverythingOnceMore(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	renew := func() {
		get[int64](t)(s.SaveApproval(t.Context(), id, exampleBank, approval("renewed", account(main, "Main", "EUR"))))
	}
	recent := func() {
		r := readOf(t, s, id, entry("a", model.StatusBooked, 100))
		r.Accounts[0].FullRefused, r.Accounts[0].From = true, "2025-12-01"
		must(t, noKeys(s.SaveRead(t.Context(), r)))
	}
	state := func() []bool {
		a := find(t, s, main)
		return []bool{a.FullRefused, a.CatchUp}
	}
	read(t, s, id, entry("old", model.StatusBooked, 100))
	renew()
	equal(t, state(), []bool{false, false})

	recent()
	equal(t, state(), []bool{true, false})
	renew()
	renew()
	equal(t, state(), []bool{false, true})

	recent()
	equal(t, state(), []bool{true, false})
	equal(t, rows(t, s.db, `SELECT reference FROM entries ORDER BY reference`), "a\nold\n")
}

func TestAFullReadOfRecentDaysTracesFromTheOldestPendingEntryItKeeps(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, saved(savings, "waiting", model.StatusPending, "2025-10-01"))
	_, err := s.db.Exec(`UPDATE accounts SET catch_up = 1 WHERE hash = ?`, savings)
	must(t, err)
	r := readOf(t, s, id)
	for i := range r.Accounts {
		r.Accounts[i].From = "2025-12-01"
	}
	must(t, noKeys(s.SaveRead(t.Context(), r)))
	equal(t, find(t, s, savings).TracedFrom, model.Date("2025-09-17"))
}

func TestOnlyTheOwnerNamesAnAccountOrChoosesItsIcon(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	for who, tried := range map[string]struct {
		person model.Person
		hash   string
	}{
		"another member":     {h.jamie, pocket},
		"the admin":          {h.alex, pocket},
		"a member, unshared": {h.sam, savings},
		"an unknown account": {h.alex, "hash-none"},
	} {
		t.Run(who, func(t *testing.T) {
			wantErr(t, h.NameAccount(t.Context(), tried.person, tried.hash, "Rainy days"), model.ErrNotFound)
			wantErr(t, h.SetAccountIcon(t.Context(), tried.person, tried.hash, "piggy"), model.ErrNotFound)
		})
	}
	equal(t, given(t, h.Store, pocket), "/")

	must(t, h.NameAccount(t.Context(), h.sam, pocket, "Rainy days"))
	must(t, h.SetAccountIcon(t.Context(), h.sam, pocket, "piggy"))
	// The admin owns what nobody was given.
	must(t, h.NameAccount(t.Context(), h.alex, savings, "Trips"))
	equal(t, given(t, h.Store, pocket), "Rainy days/piggy")
	equal(t, given(t, h.Store, savings), "Trips/")
}

func TestACardIsNamedAndUnnamed(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	must(t, s.NameCard(t.Context(), "1111", "Food"))
	must(t, s.NameCard(t.Context(), "1111", "Groceries card"))
	must(t, s.NameCard(t.Context(), "2222", "Trips"))
	must(t, s.NameCard(t.Context(), "2222", ""))
	equal(t, get[map[string]string](t)(s.CardNames(t.Context())), map[string]string{"1111": "Groceries card"})
}

func TestNamesAndIconsOutlastARenewalAHandoverAndACardChangingHands(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	alex := get[model.Person](t)(s.Claim(t.Context(), "alex@example.test"))
	sam := add(t, s, "Sam", "")
	must(t, s.NameAccount(t.Context(), alex, savings, "Rainy days"))
	must(t, s.SetAccountIcon(t.Context(), alex, savings, "piggy"))
	must(t, s.NameCard(t.Context(), "1111", "Food"))

	get[int64](t)(s.SaveApproval(t.Context(), id, exampleBank, approval("renewed", account(main, "Main", "EUR"), account(savings, "Holidays", "EUR"))))
	must(t, s.GiveAccount(t.Context(), alex, savings, sam.ID))
	for _, person := range []int64{sam.ID, alex.ID} {
		must(t, s.ChangePerson(t.Context(), sam.ID, model.PersonChange{Pays: []model.WayOwner{{Way: card("1111"), Person: person}}}))
	}

	equal(t, given(t, s, savings), "Rainy days/piggy")
	equal(t, get[map[string]string](t)(s.CardNames(t.Context())), map[string]string{"1111": "Food"})
}

func TestARemovedPersonsPrivateAccountsLoseTheirNameAndIcon(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	h.exec(`UPDATE accounts SET owner = ?`, h.sam.ID)
	for _, hash := range []string{main, pocket} {
		must(t, h.NameAccount(t.Context(), h.sam, hash, "Mine"))
		must(t, h.SetAccountIcon(t.Context(), h.sam, hash, "star"))
	}
	must(t, h.RemovePerson(t.Context(), h.sam.ID))
	equal(t, given(t, h.Store, pocket), "/")
	equal(t, given(t, h.Store, main), "Mine/star")
}

func TestAStoppedOrStartedCountForgetsTheShownBalance(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id)
	both := []string{main, savings}
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: both, Confirmed: both}, nothingKept))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{savings}}, nothingKept))
	a := find(t, s, main)
	equal(t, a.Shown, model.Balance{})
	equal(t, a.ShownRead, time.Time{})
}

func TestMigratingShowsTheBalanceAlreadyStored(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	must(t, (&Store{dir: dir, db: old}).migrate(t.Context(), versions[:12]))
	_, err = old.Exec(`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, last_read, balance_read, balance, booked)
		VALUES ('hash-main', 'Alex Example', 'Main', 'current', 'IE00', '', 'EUR', 1, 2000000, 1000000, 4200, 1)`)
	must(t, err)
	must(t, old.Close())

	a := find(t, open(t, dir), main)
	equal(t, []any{a.Name, a.Balance, a.Shown}, []any{"Main", model.Balance{Amount: 4200, Booked: true}, model.Balance{Amount: 4200, Booked: true}})
	equal(t, []time.Time{a.ShownRead, a.BalanceRead}, []time.Time{time.UnixMicro(1000000).UTC(), time.UnixMicro(1000000).UTC()})
	equal(t, []any{a.Given, a.Icon, a.FullRefused}, []any{"", "", false})
}
