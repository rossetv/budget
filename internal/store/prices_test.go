package store

import (
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func holdPriced(t *testing.T, s *Store, id, symbol string, made time.Time) {
	t.Helper()
	if _, err := s.Claim(t.Context(), "alex@example.com"); err != nil && !errors.Is(err, model.ErrClaimed) {
		t.Fatal(err)
	}
	_, err := s.db.ExecContext(t.Context(), `INSERT INTO assets (id, owner, kind, name, symbol, currency, set_on, created)
		SELECT ?, id, 'shares', 'Example Bond Fund', ?, 'EUR', '2026-03-02', ? FROM people`, id, symbol, toMicros(made))
	must(t, err)
}

func dueSymbols(t *testing.T, s *Store, before time.Time) []string {
	t.Helper()
	var out []string
	for _, r := range get[[]model.PriceRow](t)(s.HeldSymbols(t.Context(), before)) {
		out = append(out, r.Symbol)
	}
	return out
}

func take(t *testing.T, s *Store, forLoop bool) (n int) {
	t.Helper()
	for get[bool](t)(s.TakeLookup(t.Context(), "2026-03-02", forLoop)) {
		n++
	}
	return n
}

func TestTheLookupsOfADayAreSplitAndSurviveARestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	for range 6 {
		get[bool](t)(s.TakeLookup(t.Context(), "2026-03-02", true))
	}
	must(t, s.Close())
	s = open(t, dir)
	if loop, people := take(t, s, true), take(t, s, false); loop != 9 || people != 10 {
		t.Fatalf("after 6, got %d more for the loop and %d for people", loop, people)
	}
	if !get[bool](t)(s.TakeLookup(t.Context(), "2026-03-03", true)) {
		t.Fatal("the next day has none")
	}
}

func TestEndingADaysLookupsEndsBothShares(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	// The day already has a count.
	get[bool](t)(s.TakeLookup(t.Context(), "2026-03-02", true))
	must(t, s.EndLookups(t.Context(), "2026-03-02"))
	for _, forLoop := range []bool{true, false} {
		if take(t, s, forLoop) != 0 {
			t.Errorf("loop %v still has lookups", forLoop)
		}
	}
}

func TestHeldSymbolsAreTheOnesDueLongestWaitingFirst(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	if got := dueSymbols(t, s, noon); !slices.Equal(got, []string{model.ProbeSymbol}) {
		t.Fatalf("with nothing held, got %v", got)
	}
	for i, symbol := range []string{"EXNEW.DEX", "EXOLD.DEX", "EXDONE.DEX", "EXLATE.DEX"} {
		made := noon.Add(-48 * time.Hour)
		if symbol == "EXLATE.DEX" {
			made = noon.Add(2 * time.Hour)
		}
		holdPriced(t, s, string(rune('a'+i)), symbol, made)
	}
	must(t, s.MarkAsked(t.Context(), "EXOLD.DEX", noon.Add(-24*time.Hour)))
	must(t, s.MarkAsked(t.Context(), "EXDONE.DEX", noon.Add(time.Hour)))
	// Never asked, but held for a shorter time than the last ask of the one before it.
	holdPriced(t, s, "e", "EXADDED.DEX", noon.Add(-time.Hour))
	if got := dueSymbols(t, s, noon); !slices.Equal(got, []string{"EXNEW.DEX", "EXOLD.DEX", "EXADDED.DEX"}) {
		t.Fatalf("got %v", got)
	}
}

func TestAPriceIsNeverWipedByWhatIsSavedWithoutOne(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	holdPriced(t, s, "a", "EXBD.LON", noon)
	l := model.Listing{Symbol: "EXBD.LON", Name: "Example Bond Fund", Exchange: "United Kingdom", Currency: "GBX"}
	must(t, s.SavePrice(t.Context(), model.PriceRow{Listing: l, Price: 12_000_000, Day: "2026-03-01", AskedAt: noon, AnsweredAt: noon}))
	must(t, s.SavePrice(t.Context(), model.PriceRow{Listing: model.Listing{Symbol: "EXBD.LON"}}))
	must(t, s.MarkAsked(t.Context(), "EXBD.LON", noon.Add(time.Hour)))
	got := get[[]model.PriceRow](t)(s.HeldSymbols(t.Context(), noon.Add(48*time.Hour)))
	want := model.PriceRow{Listing: l, Price: 12_000_000, Day: "2026-03-01", AskedAt: noon.Add(time.Hour), AnsweredAt: noon}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v", got)
	}
}

func TestPricesNobodyHoldsAreDroppedButTheStandIns(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	must(t, s.MarkAsked(t.Context(), model.ProbeSymbol, noon))
	must(t, s.MarkAsked(t.Context(), "EXGONE.DEX", noon))
	stored := func() (symbols []string) {
		must(t, s.DropUnheld(t.Context()))
		rows := get[*sql.Rows](t)(s.db.QueryContext(t.Context(), `SELECT symbol FROM prices ORDER BY symbol`))
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var symbol string
			must(t, rows.Scan(&symbol))
			symbols = append(symbols, symbol)
		}
		return symbols
	}
	if got := stored(); !slices.Equal(got, []string{model.ProbeSymbol}) {
		t.Fatalf("with nothing held, kept %v", got)
	}
	holdPriced(t, s, "a", "EXBF.AMS", noon)
	must(t, s.MarkAsked(t.Context(), "EXBF.AMS", noon))
	if got := stored(); !slices.Equal(got, []string{"EXBF.AMS", model.ProbeSymbol}) {
		t.Fatalf("with a symbol held, kept %v", got)
	}
}

func TestOnlyTheLatestDaysLookupsAreKept(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	for _, day := range []model.Date{"2026-03-02", "2026-03-03", "2026-03-04"} {
		get[bool](t)(s.TakeLookup(t.Context(), day, true))
	}
	var rows int
	must(t, s.db.QueryRowContext(t.Context(), `SELECT count(*) FROM price_lookups`).Scan(&rows))
	if rows != 1 {
		t.Fatalf("kept %d days", rows)
	}
}
