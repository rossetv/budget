package view

import (
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestSettingsSayWhenABankWithNothingCountedWasLastRead(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-05-04T11:30:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("pocket", "Pocket", ""))
	h.read(conn, model.AccountRead{Account: "pocket", State: model.AccountOpen, NoBalance: true})
	h.now = h.now.Add(time.Hour)
	s, err := h.Settings(t.Context())
	h.must(err)
	got := s.Banks[0].Updated
	if got == nil || got.Format(time.RFC3339) != "2027-05-04T11:30:00Z" {
		t.Errorf("Settings says the bank was read at %v", got)
	}
}

// twoHeld is a household with the shared account and one of the admin's given to Sam, at a second bank.
func twoHeld(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", "Everyday, Current, EUR, ending 1111", "IE29AIBK93115212341111"))
	h.read(conn, counted("theirs", 4200))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "theirs", h.sam.ID))
	return h
}

func TestSettingsSayOnlyTheNameAndOwnerOfSomeoneElsesAccount(t *testing.T) {
	t.Parallel()
	h := twoHeld(t)
	s, err := h.Settings(t.Context())
	h.must(err)
	got := s.Banks[1]
	if want := (model.AccountChoice{ID: "theirs", Name: "Everyday, Current, EUR, ending 1111", Owner: h.sam.ID}); len(got.Accounts) != 1 || got.Accounts[0] != want {
		t.Errorf("the admin gets %+v, want %+v", got.Accounts, want)
	}
	if got.Updated != nil {
		t.Errorf("and is told it was read at %v", got.Updated)
	}
	if own := s.Banks[0].Accounts[0]; own.Owner != 0 || own.Ending != "5678" || own.Currency != "EUR" {
		t.Errorf("the admin's own account shows %+v", own)
	}
}

func TestSettingsNameAnothersAccountARenewalLeftOutForDisconnectingAlone(t *testing.T) {
	t.Parallel()
	h := twoHeld(t)
	before, err := h.Settings(t.Context())
	h.must(err)
	if gone := before.Banks[1].Gone; gone == nil || len(gone) != 0 {
		t.Errorf("with every account listed, gone is %#v, not an empty list", gone)
	}
	h.approve(before.Banks[1].ID, "Sample Bank", h.now.AddDate(0, 0, 90), account("other", "Other", ""))
	s, err := h.Settings(t.Context())
	h.must(err)
	got := s.Banks[1]
	want := []model.GoneAccount{{Name: "Everyday, Current, EUR, ending 1111", Owner: h.sam.ID}}
	if !slices.Equal(got.Gone, want) || len(got.Accounts) != 1 || got.Accounts[0].ID != "other" {
		t.Errorf("the admin gets %+v and %+v gone", got.Accounts, got.Gone)
	}
}

func TestATopUpFromAnAccountTheAdminCannotSeeIsNamedByTheStatement(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for _, day := range []model.Date{"2027-04-14", "2027-04-21", "2027-04-28"} {
		e := bought(day, "", 5000)
		e.Credit, e.Kind, e.Creditor, e.Card = true, model.EntryTransfer, model.Party{}, model.Card{}
		e.Debtor = model.Party{Name: "Statement Words", IBAN: "IE29AIBK93115212340000"}
		entries = append(entries, e)
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, entries...)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("source", "Private Name", "IE29AIBK93115212340000"))
	from := func() string {
		s, err := h.Settings(t.Context())
		h.must(err)
		if len(s.Budget.Transfers) != 1 {
			t.Fatalf("got %d transfers", len(s.Budget.Transfers))
		}
		return s.Budget.Transfers[0].From
	}
	if got := from(); got != "Private Name" {
		t.Errorf("from the admin's own account: %q", got)
	}
	h.must(h.store.GiveAccount(t.Context(), h.alex, "source", h.sam.ID))
	if got := from(); got != "Statement Words" {
		t.Errorf("from Sam's account: %q", got)
	}
}
