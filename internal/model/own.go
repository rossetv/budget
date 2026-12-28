package model

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode"
)

// Number is the account's number, in whichever form the bank gives it.
func (p Party) Number() string {
	if p.IBAN != "" {
		return p.IBAN
	}
	return p.OtherID
}

// OtherSide gives the side of an entry that is not the account itself. Some banks swap the two when
// money comes back.
func (a Account) OtherSide(e Entry) Party {
	side, back := e.Creditor, e.Debtor
	if e.Credit {
		side, back = back, side
	}
	if a.is(side) && back != (Party{}) && !a.is(back) {
		return back
	}
	return side
}

func (a Account) is(p Party) bool {
	if p.Number() != "" {
		return SameNumber(p.Number(), a.Number())
	}
	return SameName(p.Name, a.Holder)
}

// SameName ignores case, spacing and the order of the words, which banks vary. Two empty names are not the same.
func SameName(a, b string) bool {
	// Names that differ in what letters they hold are told apart without sorting their words, which allocates.
	if letterSum(a) != letterSum(b) {
		return false
	}
	words := func(s string) []string {
		w := strings.Fields(strings.ToLower(s))
		slices.Sort(w)
		return w
	}
	one := words(a)
	return len(one) > 0 && slices.Equal(one, words(b))
}

// letterSum ignores what SameName ignores.
func letterSum(s string) (sum int) {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			sum += int(unicode.ToLower(r))
		}
	}
	return sum
}

// SameNumber ignores case and spacing. Two empty numbers are not the same.
func SameNumber(a, b string) bool {
	a = plainNumber(a)
	return a != "" && a == plainNumber(b)
}

func plainNumber(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), "")) }

// MarkNumber stands for the account number on the other side of an entry, in place of the number itself.
// The entry's own account goes into it, so that the marks of two accounts cannot be compared.
func MarkNumber(account, number string) string {
	number = plainNumber(number)
	if number == "" {
		return ""
	}
	return digest(account, number)
}

func digest(account, what string) string {
	sum := sha256.Sum256([]byte(account + "\n" + what))
	return hex.EncodeToString(sum[:16])
}
