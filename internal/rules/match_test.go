package rules

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAsManyPrivateRowsAsCanBeFindTheirPair(t *testing.T) {
	// A row is "from>to day", where an empty end is a row nobody has: "a>" only leaves a, ">b" only reaches b.
	type row struct {
		account string
		credit  bool
		day     int
		names   string // the account the row names, or "someone" else
	}
	out := func(account string, day int) row { return row{account: account, day: day} }
	in := func(account string, day int) row { return row{account: account, credit: true, day: day} }
	naming := func(r row, other string) row { r.names = other; return r }
	cases := []struct {
		name string
		rows []row
		want []string // the rows that are moves, with their other side
	}{
		{"on through a pocket", []row{out("a", 1), in("b", 1), out("b", 1), in("c", 1)},
			[]string{"a out 1 b", "b in 1 a", "b out 1 c", "c in 1 b"}},
		{"a chain of four", []row{out("a", 1), in("b", 1), out("b", 2), in("c", 2), out("c", 3), in("d", 3)},
			[]string{"a out 1 b", "b in 1 a", "b out 2 c", "c in 2 b", "c out 3 d", "d in 3 c"}},
		{"two moves of one amount on one day", []row{naming(out("a", 1), "b"), in("b", 1), out("c", 1), naming(in("d", 1), "c")},
			[]string{"a out 1 b", "b in 1 a", "c out 1 d", "d in 1 c"}},
		{"a payment beside a move", []row{out("a", 1), in("b", 1), naming(out("a", 1), "someone")},
			[]string{"a out 1 b", "b in 1 a"}},
		{"rows that name each other stay together", []row{naming(out("a", 1), "c"), naming(in("c", 3), "a"), in("b", 1), out("d", 3)},
			[]string{"a out 1 c", "b in 1 d", "c in 3 a", "d out 3 b"}},
		{"nearer days where no pair is lost", []row{out("a", 1), in("b", 3), in("c", 1)},
			[]string{"a out 1 c", "c in 1 a"}},
		{"farther days where one is gained", []row{out("a", 3), in("b", 3), out("c", 1), in("d", 5)},
			[]string{"a out 3 d", "b in 3 c", "c out 1 b", "d in 5 a"}},
		{"never two rows of one account, nor too far apart", []row{out("a", 1), in("a", 1), in("b", 5)},
			nil},
	}
	numbers := map[string]string{"a": someIBAN, "b": ownIBAN, "c": "SYNTHETIC-C", "d": "SYNTHETIC-D", "someone": "SYNTHETIC-X"}
	for _, c := range cases {
		// Every order of the account ids, and the rows both ways round.
		for _, ids := range orders([]string{"1", "2", "3", "4"}) {
			for _, backwards := range []bool{false, true} {
				hash := map[string]string{"a": ids[0], "b": ids[1], "c": ids[2], "d": ids[3]}
				names := map[string]string{}
				var l model.Ledger
				for name, id := range hash {
					names[id] = name
					l.Accounts = append(l.Accounts, model.Account{Hash: id, IBAN: numbers[name], Holder: "Alex Example", Currency: "EUR"})
				}
				read := map[[2]string]string{}
				for i, r := range c.rows {
					e := model.Entry{Account: hash[r.account], Key: fmt.Sprint(i), Kind: model.EntryTransfer, Status: model.StatusBooked,
						Currency: "EUR", Amount: 30000, Credit: r.credit, BookingDate: model.Date("2026-05-01").AddDays(r.day - 1)}
					if r.names != "" {
						party := model.Party{Name: "Sam Sample", IBAN: numbers[r.names]}
						if r.credit {
							e.Debtor = party
						} else {
							e.Creditor = party
						}
					}
					l.Entries = append(l.Entries, e)
					way := "out"
					if r.credit {
						way = "in"
					}
					read[[2]string{e.Account, e.Key}] = fmt.Sprintf("%s %s %d", r.account, way, r.day)
				}
				if backwards {
					slices.Reverse(l.Entries)
				}
				var got []string
				for k, other := range Moves(l) {
					got = append(got, read[k]+" "+names[other])
				}
				slices.Sort(got)
				if !slices.Equal(got, c.want) {
					t.Fatalf("%s, ids %v: moves %q, want %q", c.name, maps.Clone(hash), got, c.want)
				}
			}
		}
	}
}

func orders(of []string) [][]string {
	if len(of) < 2 {
		return [][]string{of}
	}
	var out [][]string
	for i, first := range of {
		for _, rest := range orders(slices.Delete(slices.Clone(of), i, i+1)) {
			out = append(out, append([]string{first}, rest...))
		}
	}
	return out
}
