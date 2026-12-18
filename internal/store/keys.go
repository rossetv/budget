package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

// An entry's key is the bank's reference where that tells it from every other entry of its account. Where
// there is none, or the bank gave it to entries that differ, the key is made of what the entry is:
//
//	reference/booking date/±amount/currency#n
//
// where n counts among the entries that are alike in all of that. Those are told apart by their other
// content as far as it reaches, so that a stored one keeps its key when a read brings it again. A pending
// entry's key starts with "pending/" and lasts only until the next read.

const pendingKey = "pending/"

// storedKey is a booked entry or a trace already stored.
type storedKey struct {
	key       string
	reference string
	base      string     // the key without its count, as if the reference were shared
	day       model.Date // the booking date
	money     string     // the direction, amount and currency
	content   string     // empty for a trace, which keeps none
	movable   bool
}

func storedKeys(ctx context.Context, tx *sql.Tx, account string) ([]storedKey, error) {
	entries, err := list(ctx, tx, func(scan func(...any) error) (storedKey, error) {
		e, err := scanEntry(scan)
		return storedKey{key: e.Key, reference: e.Reference, base: alike(e.Reference, e), day: e.BookingDate, money: money(e), content: content(e), movable: movable(e)}, err
	}, `SELECT `+entryColumns+` FROM entries WHERE account = ? AND status = ? ORDER BY key`, account, model.StatusBooked)
	if err != nil {
		return nil, err
	}
	traces, err := list(ctx, tx, func(scan func(...any) error) (storedKey, error) {
		t, err := scanTrace(scan)
		e := model.Entry{Reference: t.Reference, Credit: t.Credit, Amount: t.Amount, Currency: t.Currency, BookingDate: t.BookingDate}
		return storedKey{key: t.Key, reference: t.Reference, base: alike(t.Reference, e), day: t.BookingDate, money: money(e), movable: true}, err
	}, `SELECT `+traceColumns+` FROM traces WHERE account = ? ORDER BY key`, account)
	for _, t := range traces {
		if !slices.ContainsFunc(entries, func(e storedKey) bool { return e.key == t.key }) {
			entries = append(entries, t)
		}
	}
	return entries, err
}

// movable says whether an entry can be one side of an own transfer.
func movable(e model.Entry) bool {
	return e.Status == model.StatusBooked && e.Amount != 0 && e.Card == (model.Card{}) &&
		(e.Kind == model.EntryTransfer || e.Kind == model.EntryUnknown)
}

func content(e model.Entry) string {
	data, _ := json.Marshal([]any{e.Creditor, e.Debtor, e.Card, e.Text})
	return string(data)
}

// alike is what entries without a usable reference are told apart by.
func alike(reference string, e model.Entry) string {
	return fmt.Sprintf("%s/%s/%s", reference, e.BookingDate, money(e))
}

func money(e model.Entry) string {
	sign := "+"
	if !e.Credit {
		sign = "-"
	}
	return fmt.Sprintf("%s%d/%s", sign, e.Amount, e.Currency)
}

// sameEntry says whether a stored entry and one read with its reference on another booking day are one
// entry that the bank moved, as it does by a day or so, or two, as when a standing order keeps its
// reference: the shortest a standing order repeats is a week. A reference the bank gives again within six
// days, with the same money and content, is therefore taken for the same entry when the older one is not in
// the newer read; that can happen only at the edge of the 14 days each read goes back over what is stored.
// It applies to an entry keyed by its reference alone: entries without one, or whose reference is shared,
// are told apart by what they are, so two alike on consecutive days stay two.
func sameEntry(s storedKey, e model.Entry) bool {
	days := s.day.DaysTo(e.BookingDate)
	return days > -7 && days < 7 && s.money == money(e) && (s.content == "" || s.content == content(e))
}

// assignKeys gives the entries of one read of one account their keys, and leaves out a pending entry
// that is also there booked. renamed holds stored keys that must change, as their reference turned out
// to be given to several entries.
func assignKeys(read []model.Entry, stored []storedKey) (keyed []model.Entry, renamed map[string]string) {
	// A reference is shared once two entries that differ carry it. The same entry twice in one read is one.
	shared := map[string]bool{}
	first := map[string]model.Entry{}
	for _, e := range read {
		if e.Status != model.StatusBooked || e.Reference == "" {
			continue
		}
		if f, ok := first[e.Reference]; !ok {
			first[e.Reference] = e
		} else if alike("", f) != alike("", e) || content(f) != content(e) {
			shared[e.Reference] = true
		}
	}
	for _, s := range stored {
		if f, ok := first[s.reference]; s.reference != "" && (s.key != s.reference || ok && f.BookingDate != s.day && !sameEntry(s, f)) {
			shared[s.reference] = true
		}
	}
	renamed = map[string]string{}
	groups := map[string][]storedKey{}
	booked := map[string]bool{} // references on a booked entry, read or stored
	for _, s := range stored {
		booked[s.reference] = true
		if s.key == s.reference && shared[s.reference] {
			// The first of its kind: there were no others with this reference.
			renamed[s.key] = s.base + "#1"
			s.key = renamed[s.key]
		}
		groups[s.base] = append(groups[s.base], s)
	}
	var waiting []model.Entry
	used := map[string]bool{}
	for _, e := range read {
		switch {
		case e.Status != model.StatusBooked:
			waiting = append(waiting, e)
		case e.Reference != "" && !shared[e.Reference]:
			booked[e.Reference] = true
			if !used[e.Reference] {
				used[e.Reference] = true
				e.Key = e.Reference
				keyed = append(keyed, e)
			}
		default:
			waiting = append(waiting, e)
		}
	}

	byBase := map[string][]int{}
	var order []string
	for i, e := range waiting {
		base := alike(e.Reference, e)
		if e.Status != model.StatusBooked {
			base = pendingKey + base
			if e.Reference != "" && !shared[e.Reference] && booked[e.Reference] {
				continue
			}
		}
		if byBase[base] == nil {
			order = append(order, base)
		}
		byBase[base] = append(byBase[base], i)
	}
	for _, base := range order {
		number(waiting, byBase[base], base, groups[base])
	}
	for _, e := range waiting {
		if e.Key != "" {
			keyed = append(keyed, e)
		}
	}
	return keyed, renamed
}

// number gives each of a group of alike entries the key of a stored one, or a new one.
func number(entries []model.Entry, group []int, base string, stored []storedKey) {
	slices.SortStableFunc(group, func(a, b int) int { return cmp.Compare(content(entries[a]), content(entries[b])) })
	taken := make([]bool, len(stored))
	take := func(fits func(e model.Entry, s storedKey) bool) {
		for _, i := range group {
			if entries[i].Key != "" {
				continue
			}
			for j, s := range stored {
				if !taken[j] && fits(entries[i], s) {
					taken[j], entries[i].Key = true, s.key
					break
				}
			}
		}
	}
	take(func(e model.Entry, s storedKey) bool { return s.content != "" && s.content == content(e) })
	take(func(e model.Entry, s storedKey) bool { return movable(e) == s.movable })
	// A trace stands only for an entry that can be a transfer.
	take(func(_ model.Entry, s storedKey) bool { return s.content != "" })
	n := 0
	for _, i := range group {
		if entries[i].Key != "" {
			continue
		}
		for {
			n++
			key := base + "#" + strconv.Itoa(n)
			if !slices.ContainsFunc(stored, func(s storedKey) bool { return s.key == key }) {
				entries[i].Key = key
				break
			}
		}
	}
}
