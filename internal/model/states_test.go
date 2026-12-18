package model

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStateFilesMatchThePageTypes(t *testing.T) {
	files, err := filepath.Glob("../web/static/states/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no state files: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case name == "banks":
				decode[BankList](t, raw)
			case strings.HasPrefix(name, "settings"):
				decode[Settings](t, raw)
			case strings.HasPrefix(name, "profile-"):
				decode[Profile](t, raw)
			case strings.HasPrefix(name, "setup-"):
				decode[Setup](t, raw)
			default:
				checkSums(t, decode[PeriodPage](t, raw))
			}
		})
	}
}

// decode refuses unknown fields, and finds missing ones by writing the value out again.
func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var v T
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(again, &got); err != nil {
		t.Fatal(err)
	}
	dropNew(want, got)
	if !reflect.DeepEqual(want, got) {
		t.Errorf("the file leaves out a field; in full it is\n%s", again)
	}
	checkValues(t, reflect.ValueOf(v), "")
	return v
}

// newKeys are fields of the page's JSON that the state files do not carry yet. Where a file lacks one, it is
// not held against the file.
var newKeys = []string{"trackFrom", "rate", "inAccount", "paid", "nextEvery", "nextTopUp", "currency",
	"accountCurrency", "lastShop", "shops", "olderWays", "budgets", "today", "earliest"}

// newSlices are the Go names of lists among them, which a file that lacks them leaves null.
var newSlices = []string{"Shops", "Entries"}

func dropNew(want, got any) {
	switch w := want.(type) {
	case map[string]any:
		g, _ := got.(map[string]any)
		for k, gv := range g {
			if wv, ok := w[k]; ok {
				dropNew(wv, gv)
			} else if slices.Contains(newKeys, k) {
				delete(g, k)
			}
		}
	case []any:
		g, _ := got.([]any)
		for i := range min(len(w), len(g)) {
			dropNew(w[i], g[i])
		}
	}
}

var known = map[reflect.Type][]string{
	reflect.TypeFor[PageState]():    {string(StateNew), string(StateLoading), string(StateLive), string(StateDisconnected)},
	reflect.TypeFor[SetupStep]():    {string(SetupClaim), string(SetupAdmin), string(SetupPeople), string(SetupBank), string(SetupAccounts), string(SetupTracking), string(SetupBudget), string(SetupDone)},
	reflect.TypeFor[PaceKind]():     {string(PaceSpent), string(PaceNewPeriod), string(PaceRunsOut), string(PaceUseExtra), string(PaceLeft), string(PaceBudgetGone)},
	reflect.TypeFor[WayKind]():      {string(WayCard), string(WayDebit), string(WayTransfer), string(WayOther)},
	reflect.TypeFor[LookBack]():     {string(LookBackPeriod), string(LookBackMonth), string(LookBackQuarter), string(LookBackYear), string(LookBackEverything)},
	reflect.TypeFor[Length]():       {"", string(Daily), string(Weekly), string(Monthly)},
	reflect.TypeFor[AccountKind]():  {string(AccountOther), string(AccountCurrent), string(AccountSavings)},
	reflect.TypeFor[AccountState](): {string(AccountOpen), string(AccountClosed), string(AccountBlocked), string(AccountUnreadable), string(AccountNotApproved)},
}

// checkValues finds null where the page expects a list, and words that are none of the constants.
func checkValues(t *testing.T, v reflect.Value, path string) {
	t.Helper()
	if words, ok := known[v.Type()]; ok && !slices.Contains(words, v.String()) {
		t.Errorf("%s has the unknown value %q", path, v)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			checkValues(t, v.Elem(), path)
		}
	case reflect.Slice:
		if v.IsNil() && !slices.ContainsFunc(newSlices, func(n string) bool { return strings.HasSuffix(path, "."+n) }) {
			t.Errorf("%s is null, not an empty list", path)
		}
		for i := range v.Len() {
			checkValues(t, v.Index(i), path)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			checkValues(t, v.Field(i), path+"."+v.Type().Field(i).Name)
		}
	}
}

func checkSums(t *testing.T, p PeriodPage) {
	t.Helper()
	if p.Currency != Shown(p.Currency.Code) {
		t.Errorf("%s does not have %d decimals", p.Currency.Code, p.Currency.Decimals)
	}
	f := p.Period
	if f == nil || p.Rate != nil {
		return // with a rate every amount is translated on its own, so the sums below hold only to the last digit
	}
	if f.First > f.Last || f.Last.AddDays(1) != f.Next {
		t.Errorf("the period %s to %s does not end the day before %s", f.First, f.Last, f.Next)
	}
	var spent Cents
	for _, d := range f.Days {
		var total Cents
		for i, b := range d.Purchases {
			total += b.Amount
			if i > 0 && b.Time > d.Purchases[i-1].Time {
				t.Errorf("%s is out of order: newest first, then those without a time", b.Name)
			}
			if b.ID == "" || b.Reference == "" && b.Time != "" {
				t.Errorf("%s has no id, or a time without a reference", b.Name)
			}
			if b.Date != d.Date {
				t.Errorf("%s is dated %s under %s", b.Name, b.Date, d.Date)
			}
			if len(p.Accounts) > 0 && !slices.Contains(p.Accounts, b.Account) {
				t.Errorf("%s was paid from %q, which does not count", b.Name, b.Account)
			}
		}
		if total != d.Total {
			t.Errorf("%s adds up to %d, not %d", d.Date, total, d.Total)
		}
		if d.Date < f.First || d.Date > f.Last {
			t.Errorf("%s is outside the period", d.Date)
		}
		spent += d.Total
	}
	if spent != f.Spent {
		t.Errorf("the days add up to %d, not %d", spent, f.Spent)
	}
	if f.Now != nil && f.Now.BudgetLeft+f.Now.Extra != f.Now.Balance {
		t.Errorf("budget and extra do not add up to the balance")
	}
	if f.LeftOver != nil && (f.Budget == nil || *f.LeftOver != *f.Budget-f.Spent) {
		t.Errorf("left over is not the budget less what was spent")
	}
	if (f.Now == nil) != (f.Ago > 0) {
		t.Errorf("only the current period has the state of the balance")
	}
}
