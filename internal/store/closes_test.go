package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func closesOf(t *testing.T, s *Store, person int64, asset string) []model.Close {
	t.Helper()
	return get[[]model.Close](t)(s.Closes(t.Context(), model.Person{ID: person}, asset))
}

func historyDue(t *testing.T, s *Store, round time.Time) []string {
	t.Helper()
	var out []string
	for _, h := range get[[]model.HistoryLook](t)(s.HistoryDue(t.Context(), round)) {
		out = append(out, h.Asset)
	}
	return out
}

// listedAs gives the symbol a price that holdings made before then may use.
func listedAs(t *testing.T, s *Store, symbol string) {
	t.Helper()
	must(t, s.SavePrice(t.Context(), model.PriceRow{
		Listing: model.Listing{Symbol: symbol, Currency: "EUR"}, Price: 1, Day: "2026-03-01", AnsweredAt: noon,
	}))
}

func TestOnlyTheOwnerAndViewersReadAHoldingsClosesAndItsHistory(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	holdPriced(t, s, "a", "EXWE.DEX", noon)
	_, err := s.db.ExecContext(t.Context(), `INSERT INTO people (id, name, email, look_back, colour) VALUES (8, 'Sam', 'sam@example.com', 'all', 1), (9, 'Jamie', 'jamie@example.com', 'all', 2)`)
	must(t, err)
	_, err = s.db.ExecContext(t.Context(), `INSERT INTO asset_viewers (asset, person) VALUES ('a', 8)`)
	must(t, err)
	must(t, s.SaveDaily(t.Context(), "EXWE.DEX", noon, []model.Close{{Day: "2026-02-27", Price: 2}, {Day: "2026-03-02", Price: 3}}))

	want := []model.Close{{Day: "2026-02-27", Price: 2}, {Day: "2026-03-02", Price: 3}}
	for _, person := range []int64{1, 8} {
		if got := closesOf(t, s, person, "a"); !slices.Equal(got, want) {
			t.Errorf("person %d reads %v", person, got)
		}
	}
	if _, err := s.Closes(t.Context(), model.Person{ID: 9}, "a"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a stranger reading closes got %v", err)
	}
	if _, err := s.HasHistory(t.Context(), model.Person{ID: 9}, "a"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a stranger asking for history got %v", err)
	}
}

func TestHistoryIsThereOnceBothSeriesAreAndSavingOneRemovesNoDay(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	holdPriced(t, s, "a", "EXWE.DEX", noon)
	listedAs(t, s, "EXWE.DEX")
	alex := model.Person{ID: 1}
	h := get[[]model.HistoryLook](t)(s.HistoryDue(t.Context(), noon))[0]
	must(t, s.SaveWeekly(t.Context(), h, []model.Close{{Day: "2025-01-03", Price: 5}, {Day: "2026-02-27", Price: 6}}, noon))
	if get[bool](t)(s.HasHistory(t.Context(), alex, "a")) {
		t.Error("with the weekly closes alone, history is there")
	}
	if h = get[[]model.HistoryLook](t)(s.HistoryDue(t.Context(), noon))[0]; h.Weekly || !h.Monthly {
		t.Errorf("still to fetch: %+v", h)
	}
	must(t, s.SaveMonthly(t.Context(), h, []model.Close{{Day: "2024-12-31", Price: 4}, {Day: "2026-02-27", Price: 7}}, noon))
	if !get[bool](t)(s.HasHistory(t.Context(), alex, "a")) {
		t.Error("with both, history is not there")
	}
	want := []model.Close{{Day: "2024-12-31", Price: 4}, {Day: "2025-01-03", Price: 5}, {Day: "2026-02-27", Price: 7}}
	if got := closesOf(t, s, 1, "a"); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestHistoryIsDueLongestUntriedFirstAndOnlyWithAKnownListing(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	before := noon.Add(-time.Hour)
	holdPriced(t, s, "tried", "EXWE.DEX", before.Add(-2*time.Hour))
	holdPriced(t, s, "newer", "EXWE.DEX", before.Add(time.Minute))
	holdPriced(t, s, "older", "EXWE.DEX", before)
	holdPriced(t, s, "unlisted", "EXNO.DEX", before)
	// Added since the round: what others' lookups say of the symbol is not for it.
	holdPriced(t, s, "since", "EXWE.DEX", noon.Add(time.Hour))
	listedAs(t, s, "EXWE.DEX")
	tried := get[[]model.HistoryLook](t)(s.HistoryDue(t.Context(), noon))[0]
	must(t, s.MarkHistoryTried(t.Context(), tried, noon.Add(-30*time.Minute)))
	if got := historyDue(t, s, noon.Add(-30*time.Minute)); !slices.Equal(got, []string{"older", "newer"}) {
		t.Errorf("in the round it was tried in, due: %v", got)
	}
	if got := historyDue(t, s, noon); !slices.Equal(got, []string{"older", "newer", "tried"}) {
		t.Errorf("in the next round, due: %v", got)
	}
}

func TestAHoldingChangedOrRemovedWhileItsHistoryWasAskedGetsNothing(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	holdPriced(t, s, "a", "EXWE.DEX", noon)
	listedAs(t, s, "EXWE.DEX")
	h := get[[]model.HistoryLook](t)(s.HistoryDue(t.Context(), noon.Add(time.Hour)))[0]
	must(t, s.ChangeAsset(t.Context(), model.Person{ID: 1}, "a",
		model.AssetInput{Kind: "shares", Name: "Example World ETF", Symbol: "EXBD.LON", Currency: "EUR"}))
	series := []model.Close{{Day: "2026-02-27", Price: 6}}
	must(t, s.SaveWeekly(t.Context(), h, series, noon))
	must(t, s.SaveMonthly(t.Context(), h, series, noon))
	if got := closesOf(t, s, 1, "a"); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if get[bool](t)(s.HasHistory(t.Context(), model.Person{ID: 1}, "a")) {
		t.Error("history is there")
	}
	must(t, s.RemoveAsset(t.Context(), model.Person{ID: 1}, "a"))
	must(t, s.SaveWeekly(t.Context(), h, series, noon))
}

func TestHistoryAskedBeforeATickerOrCurrencyWentAndCameBackIsNotKept(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*model.AssetInput){
		"ticker":   func(a *model.AssetInput) { a.Symbol = "EXBD.LON" },
		"currency": func(a *model.AssetInput) { a.Currency = "USD" },
	} {
		s := open(t, t.TempDir())
		holdPriced(t, s, "a", "EXWE.DEX", noon)
		listedAs(t, s, "EXWE.DEX")
		alex := model.Person{ID: 1}
		h := get[[]model.HistoryLook](t)(s.HistoryDue(t.Context(), noon.Add(time.Hour)))[0]
		held := model.AssetInput{Kind: "shares", Name: "Example World ETF", Symbol: "EXWE.DEX", Currency: "EUR"}
		other := held
		edit(&other)
		must(t, s.ChangeAsset(t.Context(), alex, "a", other))
		must(t, s.ChangeAsset(t.Context(), alex, "a", held))
		must(t, s.SaveWeekly(t.Context(), h, []model.Close{{Day: "2026-02-27", Price: 6}}, noon))
		if got := closesOf(t, s, 1, "a"); len(got) != 0 {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
