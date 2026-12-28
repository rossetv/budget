package store

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAccountsLoadOwnerViewersAndCatchUp(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	admin := get[model.Person](t)(s.Claim(t.Context(), "alex@example.test")).ID
	sam := get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.test"})).ID
	// main counts and savings does not; both are given a viewer.
	for _, q := range []string{
		`INSERT INTO account_viewers (account, person) SELECT hash, ?1 FROM accounts`,
		`UPDATE accounts SET owner = ?1, catch_up = 1 WHERE hash = 'hash-savings'`,
	} {
		_, err := s.db.ExecContext(t.Context(), q, sam)
		must(t, err)
	}

	counted, private := find(t, s, main), find(t, s, savings)
	if counted.Owner != admin || len(counted.Viewers) != 0 || counted.CatchUp {
		t.Errorf("counted account: owner %d, viewers %v, catch up %v", counted.Owner, counted.Viewers, counted.CatchUp)
	}
	if private.Owner != sam || !slices.Equal(private.Viewers, []int64{sam}) || !private.CatchUp {
		t.Errorf("private account: owner %d, viewers %v, catch up %v", private.Owner, private.Viewers, private.CatchUp)
	}
}

// threeAtHome is connected with Alex as admin, Sam and Jamie: main counts and savings does not.
func threeAtHome(t *testing.T) (s *Store, alex, sam, jamie int64) {
	t.Helper()
	s, _ = connected(t)
	alex = get[model.Person](t)(s.Claim(t.Context(), "alex@example.test")).ID
	sam = get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.test"})).ID
	jamie = get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.test"})).ID
	return s, alex, sam, jamie
}

// sees gives savings these owner and viewers.
func sees(t *testing.T, s *Store, owner any, viewers ...int64) {
	t.Helper()
	_, err := s.db.ExecContext(t.Context(), `UPDATE accounts SET owner = ? WHERE hash = ?`, owner, savings)
	must(t, err)
	for _, v := range viewers {
		_, err := s.db.ExecContext(t.Context(), `INSERT INTO account_viewers (account, person) VALUES (?, ?)`, savings, v)
		must(t, err)
	}
}

func TestAnAccountIsCountedAnewOnlyWhenEveryoneSeesItOrTheAdminConfirmsTheirOwn(t *testing.T) {
	t.Parallel()
	type who = func(alex, sam, jamie int64) (owner any, viewers []int64)
	admins := func(alex, sam, jamie int64) (any, []int64) { return nil, []int64{sam} }
	members := func(alex, sam, jamie int64) (any, []int64) { return sam, []int64{alex} }
	for name, c := range map[string]struct {
		who       who
		confirmed []string
		want      error
	}{
		"admin's own, unconfirmed":             {admins, nil, model.ErrNotShared},
		"admin's own, another confirmed":       {admins, []string{main}, model.ErrNotShared},
		"admin's own, confirmed":               {admins, []string{savings}, nil},
		"admin's own, all ticked":              {func(_, sam, jamie int64) (any, []int64) { return nil, []int64{sam, jamie} }, nil, nil},
		"a member's, not all ticked":           {members, nil, model.ErrNotShared},
		"a member's, confirmed by the admin":   {members, []string{savings}, model.ErrNotShared},
		"a member's, admin not ticked":         {func(_, sam, jamie int64) (any, []int64) { return sam, []int64{jamie} }, nil, model.ErrNotShared},
		"a member's, everyone else has a tick": {func(alex, sam, jamie int64) (any, []int64) { return sam, []int64{alex, jamie} }, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, alex, sam, jamie := threeAtHome(t)
			owner, viewers := c.who(alex, sam, jamie)
			sees(t, s, owner, viewers...)

			err := s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}, Confirmed: c.confirmed}, nothingKept)

			wantErr(t, err, c.want)
			equal(t, find(t, s, savings).Counts, c.want == nil)
		})
	}
}

func TestAnAccountThatStopsCountingKeepsTheViewersItsPageSays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		choose func(alex, sam, jamie int64) model.CountChoice
		want   func(alex, sam, jamie int64) []int64
	}{
		"bank page": {
			func(_, _, _ int64) model.CountChoice { return model.CountChoice{} },
			func(_, _, _ int64) []int64 { return nil },
		},
		"the ticks of Who sees, without the owner or a stranger": {
			func(alex, _, jamie int64) model.CountChoice {
				return model.CountChoice{Viewers: map[string][]int64{savings: {jamie, alex, 999}}}
			},
			func(_, _, jamie int64) []int64 { return []int64{jamie} },
		},
		"Claude": {
			func(_, _, _ int64) model.CountChoice { return model.CountChoice{KeepEveryone: true} },
			func(_, sam, jamie int64) []int64 { return []int64{sam, jamie} },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, alex, sam, jamie := threeAtHome(t)
			sees(t, s, nil, sam)
			both := []string{main, savings}
			must(t, s.Count(t.Context(), model.CountChoice{Accounts: both, Confirmed: both}, nothingKept))
			// Nobody is left over from before it counted.
			var n int
			must(t, s.db.QueryRow(`SELECT count(*) FROM account_viewers`).Scan(&n))
			equal(t, n, 0)

			choice := c.choose(alex, sam, jamie)
			choice.Accounts = []string{main}
			must(t, s.Count(t.Context(), choice, nothingKept))

			equal(t, find(t, s, savings).Viewers, c.want(alex, sam, jamie))
		})
	}
}

func TestAnOldCountedSetSentAgainDoesNotShareAnAccountAnew(t *testing.T) {
	t.Parallel()
	s, _, _, _ := threeAtHome(t)
	both := []string{main, savings}
	old := model.CountChoice{Accounts: both, Confirmed: []string{main}}
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: both, Confirmed: both}, nothingKept))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))

	wantErr(t, s.Count(t.Context(), old, nothingKept), model.ErrNotShared)
	equal(t, find(t, s, savings).Counts, false)
}

func TestTheStateOfAnAccountNotSharedIsNotTold(t *testing.T) {
	t.Parallel()
	s, _, sam, _ := threeAtHome(t)
	sees(t, s, sam)
	_, err := s.db.ExecContext(t.Context(), `UPDATE reached SET state = ? WHERE account = ?`, model.AccountClosed, savings)
	must(t, err)
	wantErr(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}}, nothingKept), model.ErrNotShared)
}

func TestNoAccountCountsByItself(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	first := get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("first", account(main, "Main", "EUR"))))
	equal(t, find(t, s, main).Counts, false)
	get[int64](t)(s.SaveApproval(t.Context(), 0, sampleBank, approval("second", account(joint, "Joint", "EUR"))))
	must(t, s.Disconnect(t.Context(), first, nothingKept))
	equal(t, find(t, s, joint).Counts, false)
}

func TestADatabaseFromBeforeTheOwedSignKeepsItsAccounts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	must(t, (&Store{dir: dir, db: old}).migrate(t.Context(), versions[:16]))
	_, err = old.Exec(`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, last_read, shown_read, shown_balance, shown_booked)
		VALUES ('hash-card', 'Alex Example', 'Card', 'card', '', '1111', 'EUR', 1, 1, -41240, 1)`)
	must(t, err)
	const everything = `SELECT hash, holder, name, kind, iban, other_id, currency, last_read, shown_read, shown_balance, shown_booked FROM accounts`
	was := rows(t, old, everything)
	must(t, old.Close())

	db := open(t, dir).db

	equal(t, rows(t, db, everything), was)
	equal(t, rows(t, db, `SELECT owed_sign FROM accounts`), "0\n")
}
