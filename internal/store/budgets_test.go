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
		UPDATE installation SET set_up = 1, time_zone = 'Europe/Dublin';` + statements)
	must(t, err)
	return dir
}

func TestAVersionOneDatabaseComesThroughWithTheBudgetFromTheRightDay(t *testing.T) {
	t.Parallel()
	const frozen = `INSERT INTO periods (first, last, every, day, budget, currency, matched) VALUES
		('2026-01-05', '2026-01-11', 'week', 1, 60000, 'EUR', %s), ('2026-01-12', '2026-01-31', 'month', 31, 60000, 'EUR', %s);`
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
				equal(t, l.Budget, c.want.Budget)
				var entries int
				must(t, s.db.QueryRow(`SELECT count(*) FROM entries`).Scan(&entries))
				equal(t, entries, 1)
				equal(t, l.Installation.SetUp && l.Installation.TrackingAsked, true)
				equal(t, l.Installation.TrackFrom, model.Date(""))
				equal(t, l.Installation.TimeZone, "Europe/Dublin")
				people := get[[]model.Person](t)(s.People(t.Context()))
				equal(t, len(people), 1)
				equal(t, people[0].Currency, "")
				if name != "nothing kept" {
					equal(t, len(l.Kept.Periods), 2)
				}
				must(t, s.Close())
			}
		})
	}
}

func TestAnInstallationNotSetUpIsStillToBeAsked(t *testing.T) {
	t.Parallel()
	s := open(t, versionOne(t, `UPDATE installation SET set_up = 0;`))
	equal(t, ledger(t, s).Installation.TrackingAsked, false)
}

func TestAPlanReplacesTheListAndForgetsOnlyTheFrozenPeriodsItCovers(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	week := func(first model.Date) model.KeptPeriod {
		return model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.DefaultRhythm, Matched: true}
	}
	must(t, s.SetBudget(t.Context(), func(model.Ledger) (model.Budget, model.Kept, error) {
		return model.Budget{Matched: true}, model.Kept{Periods: []model.KeptPeriod{week("2026-02-02"), week("2026-02-09"), week("2026-02-16")}}, nil
	}))
	items := []model.BudgetItem{{Budget: model.Budget{Matched: true}}, {First: "2026-03-01", Budget: model.Budget{Amount: 100, Currency: "EUR", Rhythm: model.DefaultRhythm}}}
	must(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: items, Forget: &model.Span{From: "2026-02-11", To: "2026-02-12"}}, nil
	}))
	l := ledger(t, s)
	equal(t, l.Budgets, items)
	equal(t, l.Kept.Periods, []model.KeptPeriod{week("2026-02-02"), week("2026-02-16")})
	equal(t, l.Budget.Amount, model.Cents(100)) // the newest that has begun
}

func TestAPlanThatForgetsNothingKeepsEveryFrozenPeriod(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	kept := []model.KeptPeriod{{First: "2026-02-02", Last: "2026-02-08", Rhythm: model.DefaultRhythm, Matched: true}}
	must(t, s.SetBudget(t.Context(), func(model.Ledger) (model.Budget, model.Kept, error) {
		return model.Budget{Matched: true}, model.Kept{Periods: kept}, nil
	}))
	future := []model.BudgetItem{{Budget: model.Budget{Matched: true}}, {First: "2099-01-04", Budget: model.Budget{Amount: 100, Currency: "EUR", Rhythm: model.DefaultRhythm}}}
	must(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: future}, nil
	}))
	equal(t, ledger(t, s).Kept.Periods, kept)
}

func TestAFailedPlanLeavesTheListAndPeriodsAsTheyWere(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	before := ledger(t, s)
	must(t, s.SetBudget(t.Context(), func(model.Ledger) (model.Budget, model.Kept, error) {
		return model.Budget{Matched: true}, model.Kept{Periods: []model.KeptPeriod{{First: "2026-02-02", Last: "2026-02-08", Rhythm: model.DefaultRhythm}}}, nil
	}))
	before = ledger(t, s)
	bad := model.BudgetItem{First: "2026-03-01", Budget: model.Budget{Currency: "EUR"}} // a budget of nothing
	if s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{}, bad}}, nil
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
	week := func(first model.Date) model.KeptPeriod {
		return model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.DefaultRhythm, Matched: true}
	}
	s, id := connected(t)
	must(t, s.SetBudget(t.Context(), func(model.Ledger) (model.Budget, model.Kept, error) {
		return model.Budget{Matched: true}, model.Kept{Periods: []model.KeptPeriod{week("2026-02-02"), week("2026-02-09"), week("2026-02-16")}}, nil
	}))
	must(t, s.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: l.Budgets, Forget: &model.Span{From: "2026-02-09", To: "2026-02-15"}}, nil
	}))
	gapped := []model.KeptPeriod{week("2026-02-02"), week("2026-02-16")}
	same := func(l model.Ledger) model.Kept { return model.Kept{Periods: l.Kept.Periods} }
	must(t, s.Count(t.Context(), []string{main}, same))
	must(t, s.Count(t.Context(), []string{main, savings}, same))
	must(t, s.SetBudget(t.Context(), func(l model.Ledger) (model.Budget, model.Kept, error) { return l.Budget, same(l), nil }))
	must(t, s.Disconnect(t.Context(), id, same))
	equal(t, ledger(t, s).Kept.Periods, gapped)

	overlap := model.Kept{Periods: []model.KeptPeriod{week("2026-02-02"), week("2026-02-08")}}
	if s.Count(t.Context(), []string{main}, func(model.Ledger) model.Kept { return overlap }) == nil {
		t.Error("overlapping periods were kept")
	}
}
