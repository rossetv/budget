package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	main    = "hash-main"
	savings = "hash-savings"
	joint   = "hash-joint"
)

var (
	noon        = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	exampleBank = model.BankID{Country: "IE", Name: "Example Bank"}
	sampleBank  = model.BankID{Country: "IE", Name: "Sample Savings"}
)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func get[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		must(t, err)
		return v
	}
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got the error %v, want %v", got, want)
	}
}

func equal[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func account(hash, name, currency string) model.Account {
	return model.Account{
		Hash: hash, UID: "uid-" + hash, Holder: "Alex Example", Name: name, Kind: model.AccountCurrent,
		IBAN: "IE00EXMP" + hash, Currency: currency, State: model.AccountOpen,
	}
}

func approval(id string, accounts ...model.Account) model.Session {
	return model.Session{ID: id, ValidUntil: noon.AddDate(0, 3, 0), Accounts: accounts}
}

// connected has Example Bank with Main, which counts, and Holidays, which does not.
func connected(t *testing.T) (*Store, int64) {
	t.Helper()
	s := open(t, t.TempDir())
	id := get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval", account(main, "Main", "EUR"), account(savings, "Holidays", "EUR"))))
	must(t, s.Count(t.Context(), []string{main}, nothingKept))
	return s, id
}

func nothingKept(model.Ledger) model.Kept { return model.Kept{} }

func ledger(t *testing.T, s *Store) model.Ledger {
	t.Helper()
	return get[model.Ledger](t)(s.Ledger(t.Context()))
}

func find(t *testing.T, s *Store, hash string) model.Account {
	t.Helper()
	l := ledger(t, s)
	i := slices.IndexFunc(l.Accounts, func(a model.Account) bool { return a.Hash == hash })
	if i < 0 {
		t.Fatalf("no account %s", hash)
	}
	return l.Accounts[i]
}

func TestOnlyTheOwnerCanReadWhatIsStored(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "data")
	must(t, os.Mkdir(dir, 0o700))
	must(t, os.WriteFile(filepath.Join(dir, databaseFile), nil, 0o644))
	s := open(t, dir)
	get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval", account(main, "Main", "EUR"))))
	must(t, s.Backup(t.Context(), "2026-03-02"))

	// SQLite's side file is there only during a change.
	tx, err := s.db.Begin()
	must(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE installation SET set_up = 1`)
	must(t, err)

	files := 0
	must(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v", d.Name(), info.Mode())
		}
		if !d.IsDir() {
			files++
		}
		return nil
	}))
	equal(t, files, 4)
}

func TestALaterVersionKeepsTheData(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	get[model.Person](t)(s.Claim(t.Context(), "alex@example.com"))

	later := append(versions[:len(versions):len(versions)], `ALTER TABLE people ADD COLUMN nickname TEXT NOT NULL DEFAULT 'none'`)
	must(t, s.migrate(t.Context(), later))
	must(t, s.migrate(t.Context(), later))

	var email, nickname string
	must(t, s.db.QueryRow(`SELECT email, nickname FROM people`).Scan(&email, &nickname))
	equal(t, email+" "+nickname, "alex@example.com none")
}

func TestAVersionThatFailsLeavesTheDatabaseAsItWas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	bad := append(versions[:len(versions):len(versions)], `DROP TABLE traces; DROP TABLE missing;`)
	if s.migrate(t.Context(), bad) == nil {
		t.Fatal("a schema change that failed was accepted")
	}
	ledger(t, open(t, dir))
}

func TestADatabaseFromANewerVersionIsRefusedUntouched(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	_, err := s.db.Exec(`PRAGMA user_version = 99`)
	must(t, err)
	must(t, s.Close())
	before := get[[]byte](t)(os.ReadFile(filepath.Join(dir, databaseFile)))

	_, err = Open(t.Context(), dir)
	wantErr(t, err, errNewer)
	if !bytes.Equal(before, get[[]byte](t)(os.ReadFile(filepath.Join(dir, databaseFile)))) {
		t.Error("the file was changed")
	}
}

func TestEachBankKeepsItsOwnSessionAcrossRestarts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	first := get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("first", account(main, "Main", "EUR"))))
	second := get[int64](t)(s.SaveApproval(t.Context(), 0, sampleBank, approval("second", account(joint, "Joint", "EUR"))))
	must(t, s.SaveTry(t.Context(), second, model.Try{LastTry: noon, NextTry: noon.Add(time.Hour), Failures: 2}))
	must(t, s.Close())

	l := ledger(t, open(t, dir))
	equal(t, l.Connections, []model.Connection{
		{ID: first, Bank: exampleBank, AccessEnds: noon.AddDate(0, 3, 0)},
		{ID: second, Bank: sampleBank, AccessEnds: noon.AddDate(0, 3, 0), Try: model.Try{LastTry: noon, NextTry: noon.Add(time.Hour), Failures: 2}},
	})
	equal(t, []string{l.Accounts[0].UID, l.Accounts[1].UID}, []string{"uid-" + main, "uid-" + joint})
	equal(t, []int64{l.Accounts[0].Connection, l.Accounts[1].Connection}, []int64{first, second})
}

func TestABankWhoseSessionIsMissingHasEnded(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval", account(main, "Main", "EUR"))))
	// As when a copy of the database is put back without the session beside it.
	must(t, os.Remove(filepath.Join(dir, sessionFile)))

	l := ledger(t, s)
	if !l.Connections[0].Ended || l.Accounts[0].UID != "" {
		t.Errorf("the bank still looks connected: %+v %+v", l.Connections[0], l.Accounts[0])
	}
}

func TestABankThatEndedAccessIsNotAskedAboutItsAccounts(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	must(t, s.SaveTry(t.Context(), id, model.Try{Ended: true}))
	equal(t, find(t, s, main).UID, "")
	get[int64](t)(s.SaveApproval(t.Context(), id, exampleBank, approval("renewal", account(main, "Main", "EUR"))))
	equal(t, find(t, s, main).UID, "uid-"+main)
}

func TestRenewingKeepsWhatCountsAndAWaitAndMarksWhatIsNoLongerApproved(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	wait := model.Try{LastTry: noon, NextTry: noon.Add(6 * time.Hour), Failures: 1, Ended: true}
	must(t, s.SaveTry(t.Context(), id, wait))

	renewed := account(main, "Main account", "EUR")
	renewed.UID = "new-uid"
	equal(t, get[int64](t)(s.SaveApproval(t.Context(), id, exampleBank, approval("renewal", renewed))), id)

	l := ledger(t, s)
	equal(t, l.Connections[0].Try, model.Try{LastTry: noon, NextTry: noon.Add(6 * time.Hour)})
	main, holidays := find(t, s, main), find(t, s, savings)
	if !main.Counts || main.Name != "Main account" || main.UID != "new-uid" {
		t.Errorf("the renewal changed the account wrongly: %+v", main)
	}
	equal(t, holidays.State, model.AccountNotApproved)
	equal(t, holidays.UID, "")
}

func TestRenewingABankDisconnectedMeanwhileIsRefused(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	must(t, s.Disconnect(t.Context(), id, nothingKept))
	_, err := s.SaveApproval(t.Context(), id, exampleBank, approval("late", account(main, "Main", "EUR")))
	wantErr(t, err, model.ErrNotFound)
	equal(t, len(ledger(t, s).Accounts), 0)
}

func TestAnAccountReachedThroughTwoApprovalsIsOneAccount(t *testing.T) {
	t.Parallel()
	s, first := connected(t)
	shared := account(main, "Main", "EUR")
	shared.UID = "second-uid"
	second := get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("second login", shared)))
	equal(t, len(ledger(t, s).Accounts), 2)

	// It is read through the approval that still works.
	must(t, s.SaveTry(t.Context(), first, model.Try{Ended: true}))
	a := find(t, s, main)
	if a.Connection != second || a.UID != "second-uid" || !a.Counts {
		t.Errorf("read through the wrong approval: %+v", a)
	}

	must(t, s.Disconnect(t.Context(), first, nothingKept))
	equal(t, find(t, s, main).Counts, true)
}

func TestTheOnlyAccountThatCanCountCountsByItself(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		accounts []model.Account
		counts   []bool
	}{
		"one":                       {[]model.Account{account(main, "Main", "EUR")}, []bool{true}},
		"two":                       {[]model.Account{account(main, "Main", "EUR"), account(savings, "Holidays", "EUR")}, []bool{false, false}},
		"one beside a closed one":   {[]model.Account{account(main, "Main", "EUR"), {Hash: savings, Name: "Old", Currency: "EUR", State: model.AccountClosed}}, []bool{true, false}},
		"one in several currencies": {[]model.Account{account(main, "Main", "")}, []bool{false}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := open(t, t.TempDir())
			get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval", c.accounts...)))
			var counts []bool
			for _, a := range ledger(t, s).Accounts {
				counts = append(counts, a.Counts)
			}
			equal(t, counts, c.counts)
		})
	}
}

func TestTheOnlyAccountLeftAfterADisconnectionCountsByItselfAndIsReadWhole(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	first := get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("first", account(main, "Main", "EUR"))))
	second := get[int64](t)(s.SaveApproval(t.Context(), 0, sampleBank, approval("second", account(joint, "Joint", "EUR"))))
	read(t, s, second)
	before := find(t, s, joint)

	must(t, s.Disconnect(t.Context(), first, nothingKept))
	after := find(t, s, joint)
	equal(t, after.Counts, true)
	equal(t, after.Ticks, before.Ticks+1)
	equal(t, after.LastRead, time.Time{})
}

func TestWhatCountsMustBeOpenAndInOneCurrency(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	closed := account(joint, "Joint", "EUR")
	closed.State = model.AccountClosed
	get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval",
		account(main, "Main", "EUR"), account(savings, "Dollars", "USD"), closed, account("hash-many", "Many", ""))))
	for _, c := range []struct {
		ticked []string
		err    error
	}{
		{nil, model.ErrNoneCounts},
		{[]string{main, savings}, model.ErrCurrencies},
		{[]string{main, joint}, model.ErrUnusable},
		{[]string{"hash-many"}, model.ErrUnusable},
		{[]string{"hash-elsewhere"}, model.ErrNotFound},
	} {
		wantErr(t, s.Count(t.Context(), c.ticked, nothingKept), c.err)
	}
	equal(t, find(t, s, main).Counts, false)
	must(t, s.Count(t.Context(), []string{savings}, nothingKept))
	equal(t, find(t, s, savings).Counts, true)
}

func TestAnAccountThatCountsMayGoOnCountingOnceItCannotBeRead(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	must(t, noKeys(s.SaveRead(t.Context(), model.Read{Connection: id, At: noon, Accounts: []model.AccountRead{{Account: main, Ticks: 1, State: model.AccountBlocked}}})))
	equal(t, find(t, s, main).State, model.AccountBlocked)
	must(t, s.Count(t.Context(), []string{main, savings}, nothingKept))
}

func TestTickingAnewWaitsForAFreshRead(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("a", "BOOK", 100))
	equal(t, find(t, s, main).InFigures(), true)
	must(t, s.Count(t.Context(), []string{main}, nothingKept))
	equal(t, find(t, s, main).InFigures(), true)

	must(t, s.Count(t.Context(), []string{savings}, nothingKept))
	must(t, s.Count(t.Context(), []string{main}, nothingKept))
	a := find(t, s, main)
	equal(t, a.Counts, true)
	equal(t, a.LastRead, time.Time{})
	equal(t, a.Balance, model.Balance{})
}

func TestChangesThatLoseEntriesKeepWhatWasWorkedOutFromThemFirst(t *testing.T) {
	t.Parallel()
	budget := model.Cents(60000)
	week := func(first model.Date) model.KeptPeriod {
		return model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.DefaultRhythm, Budget: &budget, Currency: "EUR", Matched: true}
	}
	s, id := connected(t)
	read(t, s, id, entry("in", "BOOK", 60000))
	var seen []int
	must(t, s.Count(t.Context(), []string{main, savings}, func(l model.Ledger) model.Kept {
		seen = append(seen, len(l.Entries))
		return model.Kept{Moves: []model.Move{{Account: main, Key: "in"}}, Periods: []model.KeptPeriod{week("2026-02-16"), week("2026-02-23")}}
	}))
	must(t, s.Disconnect(t.Context(), id, func(l model.Ledger) model.Kept {
		seen = append(seen, len(l.Accounts))
		return model.Kept{Moves: []model.Move{{Account: main, Key: "in", Other: savings}}, Periods: []model.KeptPeriod{week("2026-02-23")}}
	}))
	equal(t, seen, []int{1, 2})
	// The moves went with their accounts; the periods stay.
	equal(t, ledger(t, s).Kept, model.Kept{Periods: []model.KeptPeriod{week("2026-02-23")}})

	err := s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true}}}, Periods: []model.KeptPeriod{week("2026-02-09"), week("2026-02-14")}}, nil
	})
	if err == nil {
		t.Fatal("overlapping periods were kept")
	}
}

func TestAMoveOnceRecognisedKeepsTheOtherSideFirstFound(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	keep := func(other string) func(model.Ledger) model.Kept {
		return func(model.Ledger) model.Kept {
			return model.Kept{Moves: []model.Move{{Account: savings, Key: "k", Other: other}}}
		}
	}
	must(t, s.Count(t.Context(), []string{main}, keep("")))
	must(t, s.Count(t.Context(), []string{savings}, keep(main)))
	must(t, s.Count(t.Context(), []string{main}, keep("hash-third")))
	equal(t, ledger(t, s).Kept.Moves, []model.Move{{Account: savings, Key: "k", Other: main}})
}

func TestTheBudgetIsMatchedUntilSetAndAFailedChangeKeepsIt(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	equal(t, ledger(t, s).Budgets, []model.BudgetItem{{Budget: model.Budget{Matched: true}}})
	byHand := model.Budget{Amount: 15000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}
	set := func(b model.Budget, err error) error {
		return s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
			return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: b}}}, err
		})
	}
	must(t, set(byHand, nil))
	wantErr(t, set(model.Budget{Matched: true}, model.ErrNotFound), model.ErrNotFound)
	if set(model.Budget{Currency: "EUR", Rhythm: byHand.Rhythm}, nil) == nil {
		t.Error("a budget of nothing was saved")
	}
	equal(t, ledger(t, s).Budgets, []model.BudgetItem{{Budget: byHand}})
}

func TestDisconnectingDeletesTheBanksDataAndSessionOnly(t *testing.T) {
	t.Parallel()
	s, first := connected(t)
	second := get[int64](t)(s.SaveApproval(t.Context(), 0, sampleBank, approval("second", account(joint, "Joint", "EUR"))))
	must(t, s.Count(t.Context(), []string{main, joint}, nothingKept))
	read(t, s, first, entry("mine", "BOOK", 100), traced(savings, "pocket", 200))
	jointEntry := entry("theirs", "BOOK", 300)
	jointEntry.Account = joint
	must(t, noKeys(s.SaveRead(t.Context(), model.Read{Connection: second, At: noon, Accounts: []model.AccountRead{{Account: joint, Ticks: 1, State: model.AccountOpen, Entries: []model.Entry{jointEntry}}}})))
	must(t, s.Count(t.Context(), []string{joint}, func(model.Ledger) model.Kept {
		return model.Kept{Moves: []model.Move{{Account: joint, Key: "theirs", Other: main}, {Account: main, Key: "mine"}}}
	}))

	wantErr(t, s.Disconnect(t.Context(), 99, nothingKept), model.ErrNotFound)
	must(t, s.Disconnect(t.Context(), first, nothingKept))
	l := ledger(t, s)
	equal(t, len(l.Connections), 1)
	equal(t, len(l.Accounts), 1)
	equal(t, len(l.Entries), 1)
	equal(t, len(l.Traces), 0)
	equal(t, l.Kept.Moves, []model.Move{{Account: joint, Key: "theirs", Other: main}})
	for _, table := range []string{"entries", "traces", "moves", "reached"} {
		var n int
		must(t, s.db.QueryRow(`SELECT count(*) FROM `+table+` WHERE account IN (?, ?)`, main, savings).Scan(&n))
		equal(t, n, 0)
	}
	data := get[[]byte](t)(os.ReadFile(filepath.Join(s.dir, sessionFile)))
	if bytes.Contains(data, []byte("uid-"+main)) || !bytes.Contains(data, []byte("uid-"+joint)) {
		t.Errorf("the sessions left are %s", data)
	}
}

// noKeys drops the new entries SaveRead names, for a test that needs only its error.
func noKeys(_ []model.EntryKey, err error) error { return err }
