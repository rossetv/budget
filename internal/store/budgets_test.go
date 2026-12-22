package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// versionOne writes a database as the first schema version left it, with the given statements run after.
func versionOne(t *testing.T, statements string) string {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, databaseFile))
	must(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec(versions[0] + `PRAGMA user_version = 1;
		INSERT INTO people (admin, name, email, look_back, colour) VALUES (1, 'Alex', 'alex@example.test', 'all', 0);
		INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency) VALUES ('h', 'Alex', 'Main', 'current', '', '', 'EUR');
		INSERT INTO entries (account, key, reference, status, credit, amount, currency, kind, booking_date, transaction_date, value_date,
			creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other, card_last4, card_network, text, exchange)
			VALUES ('h', 'k', 'r', 'BOOK', 0, 500, 'EUR', 'card', '2026-01-05', '', '', '', '', '', '', '', '', '', '', '[]', 'null');
		INSERT INTO moves (account, key, other) VALUES ('h', 'k', 'g'), ('h', 'm', '');
		INSERT INTO ways (kind, last4, person) VALUES ('card', '1111', 1);
		UPDATE installation SET set_up = 1;` + statements)
	must(t, err)
	return dir
}

const frozen = `INSERT INTO periods (first, last, every, day, budget, currency, matched) VALUES
	('2026-01-05', '2026-01-11', 'week', 1, 60000, 'EUR', %s), ('2026-01-12', '2026-01-31', 'month', 31, 60000, 'EUR', %s);`

func TestAVersionOneDatabaseComesThroughWithTheBudgetFromTheRightDay(t *testing.T) {
	t.Parallel()
	byHand := model.Budget{Amount: 15000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}
	for name, c := range map[string]struct {
		sql  string
		want model.BudgetItem
	}{
		"nothing kept": {`UPDATE budget SET matched = 0, amount = 15000, currency = 'EUR', every = 'month', day = 31;`,
			model.BudgetItem{Budget: byHand}},
		"kept and matched": {`UPDATE budget SET pick = 'x';` + fmt.Sprintf(frozen, "1", "1"),
			model.BudgetItem{First: "2026-02-01", Budget: model.Budget{Matched: true, Pick: "x"}}},
		"kept and typed": {`UPDATE budget SET matched = 0, amount = 15000, currency = 'EUR', every = 'month', day = 31;` + fmt.Sprintf(frozen, "0", "0"),
			model.BudgetItem{First: "2026-02-01", Budget: byHand}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := versionOne(t, c.sql)
			// Opening twice must change nothing the second time.
			for range 2 {
				s := open(t, dir)
				l := ledger(t, s)
				equal(t, l.Budgets, []model.BudgetItem{c.want})
				var entries int
				must(t, s.db.QueryRow(`SELECT count(*) FROM entries`).Scan(&entries))
				equal(t, entries, 1)
				equal(t, l.Installation.SetUp && l.Installation.TrackingAsked, true)
				equal(t, l.Installation.TrackFrom, model.Date(""))
				people := get[[]model.Person](t)(s.People(t.Context()))
				equal(t, len(people), 1)
				equal(t, people[0].Currency, "")
				equal(t, people[0].TimeZone, "")
				if name != "nothing kept" {
					equal(t, len(l.Kept.Periods), 2)
				}
				must(t, s.Close())
			}
		})
	}
}

// untouched are the tables, and in people and installation the columns, the migration must leave as they were.
var untouched = []string{
	`SELECT * FROM moves ORDER BY account, key`,
	`SELECT * FROM periods ORDER BY first`,
	`SELECT hash, holder, name, kind, iban, other_id, currency, counts, ticks, last_read, balance_read, balance, booked FROM accounts ORDER BY hash`,
	// The columns of the first version, as later ones add to the table.
	`SELECT id, account, key, reference, status, credit, amount, currency, kind, booking_date, transaction_date, value_date,
		creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other, card_last4, card_network,
		text, exchange, raw FROM entries ORDER BY id`,
	`SELECT * FROM ways ORDER BY kind, last4`,
	`SELECT id, admin, name, email, look_back, colour, picture, picture_version FROM people ORDER BY id`,
	`SELECT id, bank_country, bank_name, set_up FROM installation`,
}

func dump(t *testing.T, db *sql.DB) (out []string) {
	t.Helper()
	for _, query := range untouched {
		rows, err := db.Query(query)
		must(t, err)
		cols, err := rows.Columns()
		must(t, err)
		for rows.Next() {
			values := make([]any, len(cols))
			for i := range values {
				values[i] = new(any)
			}
			must(t, rows.Scan(values...))
			line := query + ":"
			for _, v := range values {
				line += fmt.Sprintf(" %v", *v.(*any))
			}
			out = append(out, line)
		}
		must(t, rows.Err())
		must(t, rows.Close())
	}
	return out
}

func TestTheMigrationChangesNothingItWasNotMeantTo(t *testing.T) {
	t.Parallel()
	dir := versionOne(t, fmt.Sprintf(`UPDATE budget SET pick = 'x';`+frozen+
		`INSERT INTO periods (first, last, every, day, budget, currency, matched) VALUES ('2026-02-01', '2026-02-01', 'day', 0, NULL, '', 0);`, "1", "0"))
	old, err := sql.Open("sqlite", filepath.Join(dir, databaseFile))
	must(t, err)
	before := dump(t, old)
	must(t, old.Close())
	equal(t, len(before) > 6, true)

	s := open(t, dir)
	equal(t, dump(t, s.db), before)
	equal(t, len(ledger(t, s).Kept.Moves), 2)
}

func TestAnInstallationNotSetUpIsStillToBeAsked(t *testing.T) {
	t.Parallel()
	s := open(t, versionOne(t, `UPDATE installation SET set_up = 0;`))
	equal(t, ledger(t, s).Installation.TrackingAsked, false)
}

func TestAPlanReplacesTheListAndThePeriodsExactly(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	kept := []model.KeptPeriod{week("2026-02-02"), week("2026-02-09"), week("2026-02-16"), week("2026-02-23")}
	keep(t, s, kept...)
	items := []model.BudgetItem{{Budget: model.Budget{Matched: true}}, {First: "2026-03-01", Budget: model.Budget{Amount: 100, Currency: "EUR", Rhythm: model.DefaultRhythm}}}
	cut := week("2026-02-09")
	cut.Last, cut.Matched = "2026-02-12", false
	after := []model.KeptPeriod{kept[0], cut, kept[3]} // one kept, one shortened, one dropped
	must(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: items, Periods: after}, nil
	}))
	l := ledger(t, s)
	equal(t, l.Budgets, items)
	equal(t, l.Kept.Periods, after)
}

func TestAFailedPlanLeavesTheListAndPeriodsAsTheyWere(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	keep(t, s, week("2026-02-02"))
	before := ledger(t, s)
	bad := model.BudgetItem{First: "2026-03-01", Budget: model.Budget{Currency: "EUR"}} // a budget of nothing
	if s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{}, bad}, Periods: nil}, nil
	}) == nil {
		t.Fatal("a plan with a budget of nothing was saved")
	}
	wantErr(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{}, model.ErrOnlyBudget
	}), model.ErrOnlyBudget)
	equal(t, ledger(t, s), before)
}

func TestARateOnceKeptIsNeverOverwrittenExceptOnRequest(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	_, err := s.RatesOn(t.Context(), "2026-03-01")
	wantErr(t, err, model.ErrNotFound)
	must(t, s.SaveRates(t.Context(), model.DayRates{Day: "2026-03-01", PerUnit: map[string]float64{"EUR": 500}}, false))
	must(t, s.SaveRates(t.Context(), model.DayRates{Day: "2026-03-01", PerUnit: map[string]float64{"EUR": 999, "USD": 1}}, false))
	must(t, s.SaveRates(t.Context(), model.DayRates{Day: "2026-03-02"}, false))
	got := get[model.DayRates](t)(s.RatesOn(t.Context(), "2026-03-05"))
	equal(t, got, model.DayRates{Day: "2026-03-01", PerUnit: map[string]float64{"EUR": 500}})
	equal(t, get[[]model.Date](t)(s.RateDays(t.Context(), "2026-03-01", "2026-03-31")), []model.Date{"2026-03-01", "2026-03-02"})
	equal(t, get[[]model.Date](t)(s.RateDays(t.Context(), "2026-03-02", "2026-03-02")), []model.Date{"2026-03-02"})
	equal(t, get[[]model.Date](t)(s.RateDays(t.Context(), "2026-02-01", "2026-03-01")), []model.Date{"2026-03-01"})
	must(t, s.SaveRates(t.Context(), model.DayRates{Day: "2026-03-01", PerUnit: map[string]float64{"EUR": 510}}, true))
	equal(t, get[model.DayRates](t)(s.RatesOn(t.Context(), "2026-03-01")).PerUnit["EUR"], 510.0)
}

func TestAPersonKeepsTheCurrencyTheyChose(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	p := get[model.Person](t)(s.Claim(t.Context(), "alex@example.test"))
	usd := "USD"
	must(t, s.ChangePerson(t.Context(), p.ID, model.PersonChange{Currency: &usd}))
	equal(t, get[model.Person](t)(s.PersonByEmail(t.Context(), "alex@example.test")).Currency, "USD")
}

func TestTheTrackingChoiceIsKept(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom, i.TrackingAsked = "2026-01-01", true }))
	i := ledger(t, s).Installation
	equal(t, i.TrackFrom, model.Date("2026-01-01"))
	equal(t, i.TrackingAsked, true)
}

func TestKeptPeriodsWithAGapAreSavedAgainByEveryPathThatSavesThem(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	keep(t, s, week("2026-02-02"), week("2026-02-09"), week("2026-02-16"))
	must(t, s.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: l.Budgets, Periods: []model.KeptPeriod{week("2026-02-02"), week("2026-02-16")}}, nil
	}))
	gapped := []model.KeptPeriod{week("2026-02-02"), week("2026-02-16")}
	same := func(l model.Ledger) model.Kept { return model.Kept{Periods: l.Kept.Periods} }
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, same))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}}, same))
	must(t, s.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: l.Budgets, Periods: l.Kept.Periods}, nil
	}))
	must(t, s.Disconnect(t.Context(), id, same))
	equal(t, ledger(t, s).Kept.Periods, gapped)

	overlap := model.Kept{Periods: []model.KeptPeriod{week("2026-02-02"), week("2026-02-08")}}
	// One day shared is overlap too.
	if s.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: l.Budgets, Periods: overlap.Periods}, nil
	}) == nil {
		t.Error("periods sharing a day were kept")
	}
	equal(t, ledger(t, s).Kept.Periods, gapped)
}

// keep saves these periods beside the one matched budget.
func keep(t *testing.T, s *Store, periods ...model.KeptPeriod) {
	t.Helper()
	must(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true}}}, Periods: periods}, nil
	}))
}

func week(first model.Date) model.KeptPeriod {
	return model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.DefaultRhythm, Matched: true}
}

func TestRatesBetweenGivesTheKeptDaysInRangeOldestFirst(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	equal(t, get[[]model.DayRates](t)(s.RatesBetween(ctx, "2026-03-01", "2026-03-31")), []model.DayRates{})
	must(t, s.SaveRates(ctx, model.DayRates{Day: "2026-03-10", PerUnit: map[string]float64{"EUR": 530, "USD": 480}}, false))
	must(t, s.SaveRates(ctx, model.DayRates{Day: "2026-03-01", PerUnit: map[string]float64{"EUR": 500}}, false))
	must(t, s.SaveRates(ctx, model.DayRates{Day: "2026-03-05"}, false))
	must(t, s.SaveRates(ctx, model.DayRates{Day: "2026-03-20", PerUnit: map[string]float64{"EUR": 540}}, false))
	must(t, s.SaveRates(ctx, model.DayRates{Day: "2026-02-28", PerUnit: map[string]float64{"EUR": 490}}, false))

	got := get[[]model.DayRates](t)(s.RatesBetween(ctx, "2026-03-01", "2026-03-20"))
	equal(t, got, []model.DayRates{
		{Day: "2026-03-01", PerUnit: map[string]float64{"EUR": 500}},
		{Day: "2026-03-10", PerUnit: map[string]float64{"EUR": 530, "USD": 480}},
		{Day: "2026-03-20", PerUnit: map[string]float64{"EUR": 540}},
	})
	equal(t, get[[]model.DayRates](t)(s.RatesBetween(ctx, "2026-03-02", "2026-03-19")), []model.DayRates{
		{Day: "2026-03-10", PerUnit: map[string]float64{"EUR": 530, "USD": 480}},
	})
	equal(t, get[[]model.DayRates](t)(s.RatesBetween(ctx, "2026-04-01", "2026-04-30")), []model.DayRates{})
}
