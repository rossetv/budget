package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// offered writes each repeat as its account, direction, amount and whether it is an own move.
func (h *home) offered(p model.Person) []string {
	h.t.Helper()
	var out []string
	for _, r := range h.repeats(p) {
		out = append(out, fmt.Sprintf("%s in=%t %d own=%t", r.Account.ID, r.Incoming, r.Amount, r.Own))
	}
	slices.Sort(out)
	return out
}

// ownMoves are a transfer each month from the main account to the other, and one the bank's words alone mark.
func ownMoves() (main, own []model.Entry) {
	main = repeating("main", holder, 180000, false, monthly...)
	own = repeating("own", holder, 180000, true, monthly...)
	for i := range main {
		main[i].Creditor.IBAN = "IE29AIBK93115212340000"
		own[i].Debtor.IBAN = "IE29AIBK93115212345678"
		main[i].Text, own[i].Text = []string{"To savings"}, []string{"From main"}
	}
	pocket := repeating("own", "", 5000, true, monthly...)
	for i := range pocket {
		pocket[i].Debtor, pocket[i].Text = model.Party{}, []string{"To EUR Savings"}
	}
	return main, append(own, pocket...)
}

func TestRepeatsOfferAnOwnMoveOnceAsMoneyOut(t *testing.T) {
	t.Parallel()
	main, own := ownMoves()
	h := twoAccounts(t, append(main, repeating("main", "Example Employer", 175000, true, monthly...)...), own)

	want := []string{"main in=false 180000 own=true", "main in=true 175000 own=false"}
	if got := h.offered(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}

	// The accounts are no more the viewer's income than their owner's.
	h.must(h.store.SetViewers(t.Context(), h.alex, "own", []int64{h.sam.ID}))
	h.limit(h.sam, model.LookBackEverything)
	if got := h.offered(h.sam); !slices.Equal(got, want) {
		t.Errorf("a viewer is offered %q, want %q", got, want)
	}
}

func TestRepeatsOfferMoneyFromAnotherPersonsAccount(t *testing.T) {
	t.Parallel()
	main, own := ownMoves()
	h := twoAccounts(t, main, own[:len(monthly)])
	h.must(h.store.GiveAccount(t.Context(), h.alex, "own", h.sam.ID))
	h.must(h.store.SetViewers(t.Context(), h.sam, "own", []int64{h.alex.ID}))

	want := []string{"main in=false 180000 own=false", "own in=true 180000 own=false"}
	if got := h.offered(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestRepeatsCountAnOwnMoveByThePaymentsOfItsOffer(t *testing.T) {
	t.Parallel()
	move := func(account string, amount model.Cents, in bool, days ...model.Date) []model.Entry {
		out := repeating(account, "", amount, in, days...)
		for i := range out {
			out[i].Creditor, out[i].Debtor, out[i].Text = model.Party{}, model.Party{}, []string{"Transfer sample pot"}
		}
		return out
	}
	// Credits of the same words which no payment out matches.
	h := twoAccounts(t, move("main", 180000, false, monthly...),
		slices.Concat(move("own", 180000, true, monthly...), move("own", 700, true, "2026-10-09"),
			move("own", 900, true, "2026-11-13"), move("own", 1100, true, "2026-12-04"),
			move("own", 1300, true, "2026-09-11")))

	want := []string{"main in=false 180000 own=true"}
	if got := h.offered(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestAMoveBetweenOwnAccountsIsNamedByItsOtherAccount(t *testing.T) {
	t.Parallel()
	main, own := ownMoves()
	h := twoAccounts(t, main, own)

	// The list shows the other account; a line made of it keeps the bank's words, as others read line names.
	if got := h.repeats(h.alex); len(got) != 1 || got[0].Title != "To Own account" || got[0].Name != "To savings" {
		t.Errorf("offered %+v", got)
	}

	line := model.PlanLine{Name: "Put by", Amount: 170000, Currency: "EUR", Every: model.EveryMonth, Monthday: 25, Account: "main"}
	added, err := h.store.AddPlanLines(t.Context(), h.alex, []model.PlanLine{line})
	h.must(err)
	picks, err := h.PlanPayments(t.Context(), h.alex, added[0], "2026-11-25")
	h.must(err)
	if len(picks) != 1 || picks[0].Name != "To Own account" {
		t.Errorf("to pick from: %+v", picks)
	}
	// A name the person gave the payee stays theirs.
	h.must(h.store.RenameMerchant(t.Context(), "To savings", "Nest egg"))
	if got := h.repeats(h.alex); len(got) != 1 || got[0].Name != "Nest egg" || got[0].Title != "" {
		t.Errorf("renamed, offered %+v", got)
	}
}

func TestAPlanAsksAboutAMoveByTheAccountItWentTo(t *testing.T) {
	t.Parallel()
	move := repeating("main", holder, 176000, false, "2026-12-05")
	move[0].Creditor.IBAN, move[0].Text = "IE29AIBK93115212340000", []string{"To savings"}
	h := twoAccounts(t, move, nil)
	_, err := h.store.AddPlanLines(t.Context(), h.alex, []model.PlanLine{
		{Name: "Put by", Amount: 180000, Currency: "EUR", Every: model.EveryOnce, Start: "2026-11-01", Account: "main"}})
	h.must(err)

	var asked []string
	for _, l := range h.planOf(h.alex, h.alex).Lines {
		for _, at := range append(l.LateBefore, l.Times...) {
			if at.Maybe != nil {
				asked = append(asked, at.Maybe.Name)
			}
		}
	}
	// The question is worded "Paid to …", so it names the account alone.
	if want := []string{"Own account"}; !slices.Equal(asked, want) {
		t.Errorf("asked whether paid to %q, want %q", asked, want)
	}
}
