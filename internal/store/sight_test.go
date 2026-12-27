package store

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

const pocket = "hash-pocket"

type sightHome struct {
	*Store
	t                *testing.T
	alex, sam, jamie model.Person
}

// accountsHome has Main, which counts, Alex's Holidays and Sam's Pocket, which do not, with an entry each
// of June and August.
func accountsHome(t *testing.T) *sightHome {
	t.Helper()
	s := open(t, t.TempDir())
	h := &sightHome{Store: s, t: t}
	h.alex = get[model.Person](t)(s.Claim(t.Context(), "alex@example.test"))
	h.sam = get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.test"}))
	h.jamie = get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.test"}))
	get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("approval",
		account(main, "Main", "EUR"), account(savings, "Holidays", "EUR"), account(pocket, "Pocket", "EUR"))))
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}, Confirmed: []string{main}}, nothingKept))
	h.exec(`UPDATE accounts SET owner = ? WHERE hash = ?`, h.sam.ID, pocket)
	must(t, s.write(t.Context(), func(tx *sql.Tx) error {
		var all []model.Entry
		for _, hash := range []string{main, savings, pocket} {
			for _, day := range []model.Date{"2026-06-10", "2026-08-10"} {
				all = append(all, model.Entry{Account: hash, Key: string(day), Status: model.StatusBooked, Amount: 500, Currency: "EUR", BookingDate: day})
			}
		}
		return saveEntries(t.Context(), tx, all)
	}))
	return h
}

func (h *sightHome) exec(query string, args ...any) {
	h.t.Helper()
	_, err := h.db.ExecContext(h.t.Context(), query, args...)
	must(h.t, err)
}

// sees checks that a person is given these accounts and no others, and, asking for all three, the two
// entries of each of them and no others.
func (h *sightHome) sees(who model.Person, want ...string) {
	h.t.Helper()
	slices.Sort(want)
	var accounts []string
	for _, a := range get[[]model.SeenAccount](h.t)(h.SeenAccounts(h.t.Context(), who)) {
		accounts = append(accounts, a.Hash)
	}
	slices.Sort(accounts)
	rows := map[string]int{}
	for _, e := range h.entries(who, model.AccountSpan{Account: main}, model.AccountSpan{Account: savings}, model.AccountSpan{Account: pocket}) {
		rows[e.Account]++
	}
	if !slices.Equal(accounts, want) || !slices.Equal(slices.Sorted(maps.Keys(rows)), want) || slices.ContainsFunc(want, func(a string) bool { return rows[a] != 2 }) {
		h.t.Errorf("%s is given the accounts %v and the rows %v, want %v", who.Email, accounts, rows, want)
	}
}

func (h *sightHome) entries(who model.Person, spans ...model.AccountSpan) []model.SeenEntry {
	h.t.Helper()
	return get[[]model.SeenEntry](h.t)(h.SeenEntries(h.t.Context(), who, spans))
}

func (h *sightHome) seen(who model.Person, hash string) model.SeenAccount {
	h.t.Helper()
	all := get[[]model.SeenAccount](h.t)(h.SeenAccounts(h.t.Context(), who))
	i := slices.IndexFunc(all, func(a model.SeenAccount) bool { return a.Hash == hash })
	if i < 0 {
		h.t.Fatalf("%s is not given %s", who.Email, hash)
	}
	return all[i]
}

func TestSightGivesAPrivateAccountToItsOwnerAndThoseTickedOnly(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	h.sees(h.alex, main, savings)
	h.sees(h.sam, main, pocket)
	h.sees(h.jamie, main)

	must(t, h.SetViewers(t.Context(), h.sam, pocket, []int64{h.alex.ID, h.jamie.ID, h.jamie.ID}))
	h.sees(h.alex, main, savings, pocket)
	h.sees(h.jamie, main, pocket)

	owner, viewer := h.seen(h.sam, pocket), h.seen(h.jamie, pocket)
	if !owner.Mine || !slices.Equal(owner.Viewers, []int64{h.alex.ID, h.jamie.ID}) {
		t.Errorf("the owner is told mine %v and the viewers %v", owner.Mine, owner.Viewers)
	}
	if viewer.Mine || viewer.Viewers != nil || viewer.Approval.Bank != exampleBank {
		t.Errorf("a viewer is told mine %v, the viewers %v and the bank %v", viewer.Mine, viewer.Viewers, viewer.Approval.Bank)
	}

	must(t, h.SetViewers(t.Context(), h.sam, pocket, []int64{h.alex.ID}))
	h.sees(h.jamie, main)
	h.sees(h.alex, main, savings, pocket)
}

func TestSightDoesNotGiveSomebodyAddedLaterAnAccountEveryoneElseIsTickedOn(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	must(t, h.SetViewers(t.Context(), h.alex, savings, []int64{h.sam.ID, h.jamie.ID}))
	late := get[model.Person](t)(h.AddPerson(t.Context(), model.NewPerson{Name: "Robin", Email: "robin@example.test"}))
	h.sees(late, main)
	h.sees(h.jamie, main, savings)
}

func TestSightOfARowStartsAtTheDayAskedForAndCarriesWhatWasPutOnIt(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	const key = "2026-08-10"
	h.exec(`INSERT INTO notes (account, key, text) VALUES (?, ?, 'for the trip')`, savings, key)
	h.exec(`INSERT INTO receipts (id, account, key, image, kind, name, size) VALUES (1, ?, ?, x'00', 'pdf', 'Receipt', 1)`, savings, key)
	h.exec(`INSERT INTO entry_categories (account, key, category) VALUES (?, ?, NULL)`, savings, key)
	h.exec(`INSERT INTO exclusions (account, key, excluded) VALUES (?, ?, 1)`, savings, key)

	got := h.entries(h.alex, model.AccountSpan{Account: savings, Since: "2026-08-01"}, model.AccountSpan{Account: main})
	var days []string
	for _, e := range got {
		days = append(days, e.Account+" "+e.Key)
	}
	equal(t, days, []string{main + " 2026-06-10", main + " " + key, savings + " " + key})
	row := got[2]
	equal(t, row.Attachment, model.Attachment{Note: "for the trip",
		Receipts: []model.StoredReceipt{{ID: 1, Kind: "pdf", Name: "Receipt", Size: 1}}})
	if row.Category == nil || *row.Category != 0 || row.Excluded == nil || !*row.Excluded {
		t.Errorf("own pick %v, left out %v", row.Category, row.Excluded)
	}
	if other := got[1]; other.Note != "" || other.Category != nil || other.Excluded != nil {
		t.Errorf("another row is given %+v", other)
	}
}

func TestSightIsChangedByTheOwnerOfAnAccountThatDoesNotCountOnly(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	for name, c := range map[string]struct {
		who     model.Person
		account string
		people  []int64
	}{
		"an unknown account":             {h.sam, "hash-unknown", []int64{h.jamie.ID}},
		"a stranger":                     {h.jamie, pocket, []int64{h.jamie.ID}},
		"the admin, who is not owner":    {h.alex, pocket, []int64{h.alex.ID}},
		"an account that counts":         {h.alex, main, []int64{h.sam.ID}},
		"a tick on the owner":            {h.sam, pocket, []int64{h.jamie.ID, h.sam.ID}},
		"a tick on somebody who is gone": {h.sam, pocket, []int64{h.jamie.ID, 999}},
	} {
		if err := h.SetViewers(t.Context(), c.who, c.account, c.people); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("%s: %v, want the answer for an unknown account", name, err)
		}
	}
	h.sees(h.jamie, main)
	h.sees(h.alex, main, savings)
}

func TestSightIsNotChangedFromHowAnAccountNoLongerStands(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	others := []int64{h.sam.ID, h.jamie.ID}
	stop := model.CountChoice{Accounts: []string{savings}, Confirmed: []string{savings}, Was: map[string]model.Standing{main: {People: others}}}
	for name, err := range map[string]error{
		"ticking on one that counts by now": h.SetViewers(t.Context(), h.alex, main, others[:1], others),
		"stopping one that counted since":   h.Count(t.Context(), stop, func(model.Ledger) model.Kept { return model.Kept{} }),
	} {
		if !errors.Is(err, model.ErrChanged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	h.sees(h.jamie, main)
}

func TestSightFollowsAnAccountTheAdminGivesAway(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	must(t, h.SetViewers(t.Context(), h.alex, savings, []int64{h.jamie.ID}))
	for name, c := range map[string]struct {
		who     model.Person
		account string
		to      int64
	}{
		"an unknown account":   {h.alex, "hash-unknown", h.sam.ID},
		"somebody else's":      {h.alex, pocket, h.jamie.ID},
		"a member, of his own": {h.sam, pocket, h.jamie.ID},
		"a member, not theirs": {h.sam, savings, h.sam.ID},
		"to nobody known":      {h.alex, savings, 999},
		"to the admin":         {h.alex, savings, h.alex.ID},
	} {
		if err := h.GiveAccount(t.Context(), c.who, c.account, c.to); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("%s: %v, want the answer for an unknown account", name, err)
		}
	}
	h.sees(h.jamie, main, savings)

	must(t, h.GiveAccount(t.Context(), h.alex, savings, h.sam.ID))
	h.sees(h.sam, main, savings, pocket)
	h.sees(h.alex, main)
	h.sees(h.jamie, main)

	// One that counts goes on counting.
	must(t, h.GiveAccount(t.Context(), h.alex, main, h.sam.ID))
	if a := h.seen(h.jamie, main); !a.Counts || a.Owner != h.sam.ID {
		t.Errorf("counts %v, owner %d", a.Counts, a.Owner)
	}
}

func TestSightFollowsAnAccountAMemberGivesBack(t *testing.T) {
	t.Parallel()
	h := accountsHome(t)
	must(t, h.GiveAccount(t.Context(), h.alex, savings, h.sam.ID))
	must(t, h.SetViewers(t.Context(), h.sam, savings, []int64{h.jamie.ID}))
	h.exec(`INSERT INTO notes (account, key, text) VALUES (?, '2026-08-10', 'for the trip')`, savings)
	for name, c := range map[string]struct {
		who model.Person
		to  int64
	}{
		"the admin, taking it":   {h.alex, h.alex.ID},
		"somebody it is shown":   {h.jamie, h.alex.ID},
		"its owner, to a member": {h.sam, h.jamie.ID},
		"its owner, to himself":  {h.sam, h.sam.ID},
		"its owner, to nobody":   {h.sam, 999},
	} {
		if err := h.GiveAccount(t.Context(), c.who, savings, c.to); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("%s: %v, want the answer for an unknown account", name, err)
		}
	}
	h.sees(h.jamie, main, savings)

	must(t, h.GiveAccount(t.Context(), h.sam, savings, h.alex.ID))
	h.sees(h.alex, main, savings)
	h.sees(h.sam, main, pocket)
	h.sees(h.jamie, main)
	if a := h.seen(h.alex, savings); !a.Mine || a.Counts || len(a.Viewers) != 0 {
		t.Errorf("back with the admin: mine %v, counts %v, ticked %v", a.Mine, a.Counts, a.Viewers)
	}
	rows := h.entries(h.alex, model.AccountSpan{Account: savings, Since: "2026-08-01"})
	if len(rows) != 1 || rows[0].Note != "for the trip" {
		t.Errorf("the rows came back as %+v", rows)
	}

	// One that counts goes on counting.
	must(t, h.GiveAccount(t.Context(), h.alex, main, h.sam.ID))
	must(t, h.GiveAccount(t.Context(), h.sam, main, h.alex.ID))
	if a := h.seen(h.jamie, main); !a.Counts || a.Owner != h.alex.ID {
		t.Errorf("counts %v, owner %d", a.Counts, a.Owner)
	}
}
