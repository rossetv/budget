package model

import (
	"errors"
	"strings"
	"testing"
)

func fieldOf(err error) string {
	var f *FieldError
	if errors.As(err, &f) {
		return f.Field
	}
	return ""
}

func TestNamesAreTrimmedAndBounded(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in, want, field string
	}{
		{"  Food ", "Food", ""},
		{strings.Repeat("é", 30), strings.Repeat("é", 30), ""},
		{strings.Repeat("é", 31), "", "name"},
		{"   ", "", "name"},
		{"a\tb", "", "name"},
		{"a\xffb", "", "name"},
		{"\u200b", "", "name"},
		{"\u200d\u2060 \u0301", "", "name"},
		{"\u3164", "", "name"},
		{"\u2800", "", "name"},
		{"\u202e", "", "name"},
		{"\u2067 Food\u2069\u202a\u202b\u202c\u202d\u2066\u2068", "Food", ""},
		{"a\u200cb", "a\u200cb", ""},
		{strings.Repeat("é", 30) + "\u202e", strings.Repeat("é", 30), ""},
		{"\U0001f468\u200d\U0001f373", "\U0001f468\u200d\U0001f373", ""},
	} {
		got, err := CheckName(c.in)
		if fieldOf(err) != c.field || (c.field == "" && got != c.want) {
			t.Errorf("CheckName(%q) = %q, %v; want %q, field %q", c.in, got, err, c.want, c.field)
		}
	}
}

func TestACategoryNeedsAKnownIcon(t *testing.T) {
	t.Parallel()
	name, icon, err := CheckCategory(CategoryInput{Name: " Pets ", Icon: CategoryIcons[0]})
	if err != nil || name != "Pets" || icon != CategoryIcons[0] {
		t.Fatalf("got %q %q %v", name, icon, err)
	}
	if f := fieldOf(second(CheckCategory(CategoryInput{Name: "Pets", Icon: "nope"}))); f != "icon" {
		t.Errorf("bad icon field = %q", f)
	}
	if f := fieldOf(second(CheckCategory(CategoryInput{Name: "", Icon: CategoryIcons[0]}))); f != "name" {
		t.Errorf("bad name field = %q", f)
	}
}

func second(_, _ string, err error) error { return err }

func TestADayMustBeARealCalendarDay(t *testing.T) {
	t.Parallel()
	for d, want := range map[Date]bool{"2024-02-29": true, "2023-02-29": false, "2024-2-9": false, "": false, "x": false} {
		if got := ValidDay(d); got != want {
			t.Errorf("ValidDay(%q) = %v", d, got)
		}
	}
}

func TestTrackingNeedsAFromThatIsEmptyOrADay(t *testing.T) {
	t.Parallel()
	empty, day, junk := Date(""), Date("2024-03-01"), Date("2024-13-01")
	if _, err := CheckTracking(nil); fieldOf(err) != "from" {
		t.Errorf("nil: %v", err)
	}
	if _, err := CheckTracking(&junk); fieldOf(err) != "from" {
		t.Errorf("junk: %v", err)
	}
	if c, err := CheckTracking(&empty); err != nil || c.From != "" {
		t.Errorf("empty: %v %v", c, err)
	}
	if c, err := CheckTracking(&day); err != nil || c.From != day {
		t.Errorf("day: %v %v", c, err)
	}
}

func TestABudgetNamesTheFieldAtFault(t *testing.T) {
	t.Parallel()
	ok := BudgetInput{Amount: 100, Rhythm: Rhythm{Every: Monthly, Day: 31}}
	with := func(f func(*BudgetInput)) BudgetInput { in := ok; f(&in); return in }
	for name, c := range map[string]struct {
		in    BudgetInput
		field string
	}{
		"fine":               {ok, ""},
		"top amount":         {with(func(b *BudgetInput) { b.Amount = MaxBudget }), ""},
		"zero amount":        {with(func(b *BudgetInput) { b.Amount = 0 }), "amount"},
		"too much":           {with(func(b *BudgetInput) { b.Amount = MaxBudget + 1 }), "amount"},
		"bad first":          {with(func(b *BudgetInput) { b.First = "2024-02-30" }), "first"},
		"long pick":          {with(func(b *BudgetInput) { b.Pick = strings.Repeat("a", MaxPick+1) }), "pick"},
		"pick at limit":      {with(func(b *BudgetInput) { b.Pick = strings.Repeat("a", MaxPick) }), ""},
		"matched skips rest": {BudgetInput{Matched: true, Pick: "x"}, ""},
		"matched long pick":  {BudgetInput{Matched: true, Pick: strings.Repeat("a", MaxPick+1)}, "pick"},
		"no rhythm":          {with(func(b *BudgetInput) { b.Every = "" }), "every"},
		"daily with day":     {with(func(b *BudgetInput) { b.Every, b.Day = Daily, 1 }), "day"},
		"daily":              {with(func(b *BudgetInput) { b.Every, b.Day = Daily, 0 }), ""},
		"weekly day 8":       {with(func(b *BudgetInput) { b.Every, b.Day = Weekly, 8 }), "day"},
		"weekly day 7":       {with(func(b *BudgetInput) { b.Every, b.Day = Weekly, 7 }), ""},
		"monthly day 32":     {with(func(b *BudgetInput) { b.Day = 32 }), "day"},
		"monthly day 0":      {with(func(b *BudgetInput) { b.Day = 0 }), "day"},
		"first ignores day":  {with(func(b *BudgetInput) { b.First, b.Day = "2024-03-01", 99 }), ""},
		"first, bad every":   {with(func(b *BudgetInput) { b.First, b.Every = "2024-03-01", "yearly" }), "every"},
	} {
		if got := fieldOf(CheckBudget(c.in)); got != c.field {
			t.Errorf("%s: field %q, want %q", name, got, c.field)
		}
	}
}

func TestTimeZoneCurrencyAndPurchaseCategory(t *testing.T) {
	t.Parallel()
	if CheckTimeZone("") != nil || CheckTimeZone("Europe/Dublin") != nil {
		t.Error("empty and a real zone are fine")
	}
	if fieldOf(CheckTimeZone("Mars/Base")) != "timeZone" || fieldOf(CheckTimeZone("Local")) != "timeZone" {
		t.Error("unknown zones are refused")
	}

	other := OwnCurrencies[0]
	if k, w, err := CheckCurrency("", "EUR"); k != "" || w || err != nil {
		t.Error("empty stays empty")
	}
	if k, w, err := CheckCurrency("EUR", "EUR"); k != "" || w || err != nil {
		t.Error("the account's own is kept as empty")
	}
	if k, w, err := CheckCurrency(other, "ZZZ"); k != other || !w || err != nil {
		t.Errorf("an offered currency is kept and wakes rates: %q %v %v", k, w, err)
	}
	if _, _, err := CheckCurrency("QQQ", "EUR"); fieldOf(err) != "currency" {
		t.Error("an unknown currency is refused")
	}

	zero, neg, pos := int64(0), int64(-1), int64(5)
	if CheckPurchaseCategory(&zero) != nil || CheckPurchaseCategory(&pos) != nil {
		t.Error("0 and a positive id are fine")
	}
	if fieldOf(CheckPurchaseCategory(nil)) != "categoryId" {
		t.Error("a missing id is refused")
	}
	if fieldOf(CheckPurchaseCategory(&neg)) != "categoryId" {
		t.Error("a negative id is refused")
	}
}

func TestANoteLosesWhatDoesNotShow(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"a\x00b\u202ec\u2066d\u200b":          "abcd",
		"milk\teggs\u2028bread\u0085tea\r\n":  "milk eggs bread tea",
		"\U0001f468\u200d\U0001f373 a\u200cb": "\U0001f468\u200d\U0001f373 a\u200cb",
		"\u202e \x07":                         "",
		// A flag spelt out in tag characters, and the marks that right-to-left text is ordered by.
		"\U0001f3f4\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f": "\U0001f3f4\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f",
		"\u06dd\u0661 a\u200e(b)\u200f":                                          "\u06dd\u0661 a\u200e(b)\u200f",
	} {
		if got, err := CheckNote(&in); err != nil || got != want {
			t.Errorf("CheckNote(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}
