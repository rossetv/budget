package model

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxBudget is far above any household's budget, in minor units, and keeps sums of it from overflowing.
const MaxBudget = 1_000_000_000_000

// MaxPick is far longer than any transfer's id.
const MaxPick = 200

// MaxName is the most characters a name may have.
const MaxName = 30

// FieldError says which field of an input is at fault, and why in a plain sentence.
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Message }

func bad(field, message string) error { return &FieldError{Field: field, Message: message} }

// Seen says whether a character shows by itself.
func Seen(r rune) bool {
	// The Hangul fillers count as letters, and the blank braille pattern as a symbol; all show as nothing.
	return unicode.IsGraphic(r) && !unicode.IsSpace(r) && r != '\u2800' && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

// written holds the format characters that text is written with: the joiners of emoji and some scripts, the
// Arabic end of verse, the marks that order right-to-left text, and the tags some flags are spelt in.
var written = &unicode.RangeTable{
	R16: []unicode.Range16{{Lo: 0x06dd, Hi: 0x06dd, Stride: 1}, {Lo: 0x200c, Hi: 0x200f, Stride: 1}},
	R32: []unicode.Range32{{Lo: 0xe0020, Hi: 0xe007f, Stride: 1}},
}

// Unformatted leaves out the control and format characters, which can turn around or garble the text beside them.
func Unformatted(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && !unicode.Is(written, r) {
			return -1
		}
		return r
	}, text)
}

// Undirected leaves out the overrides, embeddings and isolates, which turn the words around a name backwards.
// Text that is not UTF-8 is given as it came, for the caller to refuse.
func Undirected(text string) string {
	if !utf8.ValidString(text) {
		return text
	}
	return strings.Map(func(r rune) rune {
		if r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069' {
			return -1
		}
		return r
	}, text)
}

// CheckName gives the name without spaces around it, or says that it is not 1 to 30 characters of text.
func CheckName(name string) (string, error) {
	name = strings.TrimSpace(Undirected(name))
	n := utf8.RuneCountInString(name)
	if utf8.ValidString(name) && n >= 1 && n <= MaxName && !strings.ContainsFunc(name, unicode.IsControl) && strings.ContainsFunc(name, Seen) {
		return name, nil
	}
	return name, bad("name", "must be 1 to 30 characters, at least one of them visible, with no control characters")
}

// CheckCategory checks a category's name and icon, and gives the name trimmed.
func CheckCategory(in CategoryInput) (name, icon string, err error) {
	if name, err = CheckName(in.Name); err != nil {
		return "", "", err
	}
	if !ValidIcon(in.Icon) {
		return "", "", bad("icon", "must be one of the category icons")
	}
	return name, in.Icon, nil
}

// ValidDay says whether d is a real calendar day written as YYYY-MM-DD.
func ValidDay(d Date) bool {
	t, err := time.Parse(time.DateOnly, string(d))
	return err == nil && DateOf(t) == d
}

// CheckTracking checks a new tracking start. A nil day asks for nothing and is refused, so that a body
// without it cannot clear the start; an empty one clears it.
func CheckTracking(from *Date) (TrackingChange, error) {
	if from == nil {
		return TrackingChange{}, bad("from", "is required, a day as YYYY-MM-DD or empty")
	}
	c := TrackingChange{From: *from}
	if c.From != "" && !ValidDay(c.From) {
		return c, bad("from", "must be a day as YYYY-MM-DD")
	}
	return c, nil
}

// CheckBudget checks what the budget rules would refuse, naming the field at fault.
func CheckBudget(in BudgetInput) error {
	if in.First != "" && !ValidDay(in.First) {
		return bad("first", "must be a day as YYYY-MM-DD, or empty for the beginning")
	}
	if len(in.Pick) > MaxPick {
		return bad("pick", "is too long")
	}
	if in.Matched {
		return nil
	}
	if in.Amount <= 0 || in.Amount > MaxBudget {
		return bad("amount", "must be more than 0 and at most 1000000000000 in minor units")
	}
	// A first day gives the day of the rhythm, so the one sent is not looked at.
	switch in.Every {
	case Daily:
		if in.First == "" && in.Day != 0 {
			return bad("day", "must be 0 for a daily budget")
		}
	case Weekly:
		if in.First == "" && (in.Day < 1 || in.Day > 7) {
			return bad("day", "must be 1 to 7 for a weekly budget")
		}
	case Monthly:
		if in.First == "" && (in.Day < 1 || in.Day > 31) {
			return bad("day", "must be 1 to 31 for a monthly budget")
		}
	default:
		return bad("every", "must be daily, weekly or monthly")
	}
	return nil
}

// CheckTimeZone accepts an IANA zone name, or empty for none chosen.
func CheckTimeZone(name string) error {
	if name == "" || ParseTimeZone(name) != nil {
		return nil
	}
	return bad("timeZone", "must be an IANA time zone name")
}

// CheckCurrency checks a person's choice against the account's own currency. The account's own is kept as
// empty, which is the account's currency whatever it becomes. wake says that rates are needed.
func CheckCurrency(code, own string) (kept string, wake bool, err error) {
	switch {
	case code == "" || code == own:
		return "", false, nil
	case slices.Contains(OwnCurrencies, code):
		return code, true, nil
	}
	return "", false, bad("currency", "must be the account's currency or one of the offered currencies")
}

// CheckPurchaseCategory checks the category of a purchase: it must be given, 0 is none, any other positive
// number chooses a category, and a negative one is refused.
func CheckPurchaseCategory(id *int64) error {
	if id == nil {
		return bad("categoryId", "is required")
	}
	if *id < 0 {
		return bad("categoryId", "must not be negative")
	}
	return nil
}

// MaxNote is the most characters a purchase's note may hold.
const MaxNote = 200

// NoteLine is a note as it is kept: on one line, trimmed, without control and format characters.
func NoteLine(text string) string { return strings.TrimSpace(Unformatted(oneLine(text))) }

func oneLine(text string) string {
	lines := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\t\n\v\f\r\u0085\u2028\u2029", r) })
	return strings.TrimSpace(strings.Join(lines, " "))
}

// CheckNote checks a purchase's note and gives it on one line, trimmed; empty removes it.
func CheckNote(in *string) (string, error) {
	if in == nil {
		return "", bad("note", "is required")
	}
	note := oneLine(*in)
	// Counted as sent, so that what is dropped makes no room.
	if utf8.RuneCountInString(note) > MaxNote {
		return "", bad("note", "is too long")
	}
	return strings.TrimSpace(Unformatted(note)), nil
}
