package store

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func card(last4 string) model.Way { return model.Way{Kind: model.WayCard, Last4: last4} }

// household has Alex, the admin, and Sam, a member with card 2222.
func household(t *testing.T) (s *Store, alex, sam model.Person) {
	t.Helper()
	s = open(t, t.TempDir())
	alex = get[model.Person](t)(s.Claim(t.Context(), "alex@example.com"))
	sam = add(t, s, "Sam", "2222")
	return s, alex, sam
}

func add(t *testing.T, s *Store, name, last4 string) model.Person {
	t.Helper()
	return get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: name, Email: name + "@example.com", Last4: last4}))
}

func TestOfManyWhoClaimAtOnceOneBecomesTheAdmin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stores := []*Store{open(t, dir), open(t, dir)}
	const claims = 8
	errs := make([]error, claims)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range claims {
		wg.Go(func() {
			<-start
			_, errs[i] = stores[i%2].Claim(t.Context(), fmt.Sprintf("person%d@example.com", i))
		})
	}
	close(start)
	wg.Wait()

	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		} else if !errors.Is(err, model.ErrClaimed) {
			t.Errorf("a late claim gives %v", err)
		}
	}
	people := get[[]model.Person](t)(stores[0].People(t.Context()))
	if won != 1 || len(people) != 1 || !people[0].Admin {
		t.Errorf("%d claims won and the people are %+v", won, people)
	}
}

func TestWhatANewPersonStartsWith(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	alex := get[model.Person](t)(s.Claim(t.Context(), " Alex@Example.com "))
	equal(t, alex, model.Person{ID: alex.ID, Admin: true, Email: "alex@example.com", LookBack: model.LookBackEverything})
	sam := get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "SAM@example.com\n"}))
	equal(t, sam, model.Person{ID: sam.ID, Name: "Sam", Email: "sam@example.com", LookBack: model.LookBackMonth, Colour: 1})

	equal(t, get[model.Person](t)(s.PersonByEmail(t.Context(), " sam@EXAMPLE.com")), sam)
	_, err := s.PersonByEmail(t.Context(), "stranger@example.com")
	wantErr(t, err, model.ErrNotFound)
	equal(t, get[[]model.Person](t)(s.People(t.Context())), []model.Person{alex, sam})
}

func TestARemovedPersonLeavesTheirCardsAndColourButNotTheirID(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	robin := add(t, s, "Robin", "")
	must(t, s.RemovePerson(t.Context(), robin.ID))
	must(t, s.RemovePerson(t.Context(), sam.ID))
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{})
	wantErr(t, s.RemovePerson(t.Context(), sam.ID), model.ErrNotFound)

	kim := add(t, s, "Kim", "")
	if kim.ID <= robin.ID {
		t.Errorf("the new person has id %d, which somebody had before", kim.ID)
	}
	equal(t, kim.Colour, 1)
	equal(t, add(t, s, "Jo", "").Colour, 2)
	wantErr(t, s.RemovePerson(t.Context(), alex.ID), model.ErrAdminFixed)
	equal(t, len(get[[]model.Person](t)(s.People(t.Context()))), 3)
}

func TestAWayOfPayingHasOneOwner(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	robin := add(t, s, "Robin", "")
	debit, rest := model.Way{Kind: model.WayDebit}, model.Way{Kind: model.WayOther}
	must(t, s.ChangePerson(t.Context(), alex.ID, model.PersonChange{Pays: []model.WayOwner{
		{Way: card("2222"), Person: robin.ID}, {Way: card("3333"), Person: sam.ID}, {Way: debit, Person: sam.ID}, {Way: rest, Person: robin.ID},
	}, Move: true}))
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): robin.ID, card("3333"): sam.ID, debit: sam.ID, rest: robin.ID})

	must(t, s.ChangePerson(t.Context(), sam.ID, model.PersonChange{Pays: []model.WayOwner{{Way: card("3333"), Person: alex.ID}}}))
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): robin.ID, debit: sam.ID, rest: robin.ID})
}

// A page drawn before the card moved says it is unticked from whoever had it then.
func TestTheAdminTakesNothingFromAThirdMemberWithoutAskingForTheMove(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	jamie := add(t, s, "Jamie", "3333")
	toAdmin := func(move bool, last4 string) model.PersonChange {
		return model.PersonChange{Pays: []model.WayOwner{{Way: card(last4), Person: alex.ID}}, Move: move}
	}

	var taken *model.CardTakenError
	if err := s.ChangePerson(t.Context(), sam.ID, toAdmin(false, "3333")); !errors.As(err, &taken) {
		t.Fatalf("got %v, want a taken card", err)
	}
	equal(t, *taken, model.CardTakenError{Holder: "Jamie", Last4: "3333"})
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): sam.ID, card("3333"): jamie.ID})

	// The card of the person being changed, and one asked for, go back with no more said.
	must(t, s.ChangePerson(t.Context(), sam.ID, toAdmin(false, "2222")))
	must(t, s.ChangePerson(t.Context(), sam.ID, toAdmin(true, "3333")))
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{})
}

// Direct debits and transfers say whose purchases are whose as cards do.
func TestDirectDebitsAndTransfersLeaveAMemberOnlyWhenAskedFor(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	jamie := add(t, s, "Jamie", "")
	for _, kind := range []model.WayKind{model.WayDebit, model.WayTransfer, model.WayOther} {
		way := model.Way{Kind: kind}
		give := func(to int64, move bool) model.PersonChange {
			return model.PersonChange{Pays: []model.WayOwner{{Way: way, Person: to}}, Move: move}
		}
		must(t, s.ChangePerson(t.Context(), sam.ID, give(sam.ID, false)))
		var taken *model.CardTakenError
		if err := s.ChangePerson(t.Context(), jamie.ID, give(jamie.ID, false)); !errors.As(err, &taken) {
			t.Fatalf("%s to a member: got %v, want taken", kind, err)
		}
		if err := s.ChangePerson(t.Context(), jamie.ID, give(alex.ID, false)); !errors.As(err, &taken) {
			t.Fatalf("%s to the admin: got %v, want taken", kind, err)
		}
		equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context()))[way], sam.ID)
		must(t, s.ChangePerson(t.Context(), jamie.ID, give(jamie.ID, true)))
		equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context()))[way], jamie.ID)
	}
}

func TestAChangeToAPersonIsMadeWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	name, email, lookBack := "Samantha", "New@example.com", model.LookBackPeriod
	change := model.PersonChange{Name: &name, Email: &email, LookBack: &lookBack, Pays: []model.WayOwner{
		{Way: card("3333"), Person: sam.ID}, {Way: card("4444"), Person: 99},
	}}
	wantErr(t, s.ChangePerson(t.Context(), sam.ID, change), model.ErrNotFound)
	equal(t, get[[]model.Person](t)(s.People(t.Context()))[1], sam)
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): sam.ID})

	change.Pays = nil
	// The second time the address is already their own.
	must(t, s.ChangePerson(t.Context(), sam.ID, change))
	must(t, s.ChangePerson(t.Context(), sam.ID, change))
	sam.Name, sam.Email, sam.LookBack = name, "new@example.com", lookBack
	equal(t, get[[]model.Person](t)(s.People(t.Context()))[1], sam)

	must(t, s.ChangePerson(t.Context(), sam.ID, model.PersonChange{}))
	equal(t, get[[]model.Person](t)(s.People(t.Context()))[1], sam)
	wantErr(t, s.ChangePerson(t.Context(), 99, change), model.ErrNotFound)
	wantErr(t, s.ChangePerson(t.Context(), alex.ID, model.PersonChange{Email: &email}), model.ErrAdminFixed)
}

func TestTwoPeopleCannotHaveOneAddress(t *testing.T) {
	t.Parallel()
	s, _, sam := household(t)
	_, err := s.AddPerson(t.Context(), model.NewPerson{Name: "Robin", Email: " ALEX@example.com", Last4: "2222"})
	wantErr(t, err, model.ErrEmailTaken)
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): sam.ID})
	taken := "Alex@example.com"
	wantErr(t, s.ChangePerson(t.Context(), sam.ID, model.PersonChange{Email: &taken}), model.ErrEmailTaken)
}

func TestTheAdminsAddressIsChangedFromOutsideTheRunningApp(t *testing.T) {
	t.Parallel()
	app, alex, _ := household(t)
	command := open(t, app.dir)
	wantErr(t, command.SetAdminEmail(t.Context(), "Sam@example.com"), model.ErrEmailTaken)
	must(t, command.SetAdminEmail(t.Context(), " Alex.New@example.com"))

	_, err := app.PersonByEmail(t.Context(), alex.Email)
	wantErr(t, err, model.ErrNotFound)
	alex.Email = "alex.new@example.com"
	equal(t, get[model.Person](t)(app.PersonByEmail(t.Context(), alex.Email)), alex)

	wantErr(t, open(t, t.TempDir()).SetAdminEmail(t.Context(), "alex@example.com"), model.ErrNotFound)
}

func TestAPicturesVersionChangesWithIt(t *testing.T) {
	t.Parallel()
	s, _, sam := household(t)
	versions := map[string]bool{"": true}
	for _, picture := range []string{"first picture", "second picture"} {
		must(t, s.SavePicture(t.Context(), sam.ID, []byte(picture)))
		equal(t, string(get[[]byte](t)(s.Picture(t.Context(), sam.ID))), picture)
		version := get[model.Person](t)(s.PersonByEmail(t.Context(), sam.Email)).Picture
		if versions[version] {
			t.Errorf("the version %q was there before", version)
		}
		versions[version] = true
	}
	must(t, s.SavePicture(t.Context(), sam.ID, nil))
	_, err := s.Picture(t.Context(), sam.ID)
	wantErr(t, err, model.ErrNotFound)
	equal(t, get[model.Person](t)(s.PersonByEmail(t.Context(), sam.Email)), sam)
	wantErr(t, s.SavePicture(t.Context(), 99, []byte("picture")), model.ErrNotFound)
}

func TestARemovedPersonsPrivateAccountsGoBackToTheAdminWithoutWhatTheyWrote(t *testing.T) {
	t.Parallel()
	s, _, sam, jamie := threeAtHome(t)
	// Sam owns both: main counts and savings does not. Both hold what Sam wrote.
	for _, q := range []string{
		`INSERT INTO notes (account, key, text) SELECT hash, 'k', 'a note' FROM accounts`,
		`INSERT INTO receipts (id, account, key, image, kind, name, size) SELECT rowid, hash, 'k', x'00', '', 'Receipt', 1 FROM accounts`,
		`INSERT INTO entry_categories (account, key) SELECT hash, 'k' FROM accounts`,
		`INSERT INTO exclusions (account, key, excluded) SELECT hash, 'k', 1 FROM accounts`,
		`INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, parked_at)
			SELECT hash, '', '', '', 0, 'EUR', 1, '2026-01-01', 0, 0 FROM accounts`,
	} {
		_, err := s.db.ExecContext(t.Context(), q)
		must(t, err)
	}
	sees(t, s, sam, jamie)
	_, err := s.db.ExecContext(t.Context(), `UPDATE accounts SET owner = ? WHERE hash = ?`, sam, main)
	must(t, err)

	must(t, s.RemovePerson(t.Context(), sam))

	for _, table := range []string{"notes", "receipts", "entry_categories", "exclusions", "parked", "account_viewers"} {
		var private, counted int
		must(t, s.db.QueryRow(`SELECT count(*) FILTER (WHERE account = ?), count(*) FILTER (WHERE account = ?) FROM `+table, savings, main).Scan(&private, &counted))
		want := 1
		if table == "account_viewers" {
			want = 0
		}
		if private != 0 || counted != want {
			t.Errorf("%s: %d rows of the private account and %d of the counted one, want 0 and %d", table, private, counted, want)
		}
	}
	var owned int
	must(t, s.db.QueryRow(`SELECT count(*) FROM accounts WHERE owner IS NOT NULL`).Scan(&owned))
	equal(t, owned, 0)
	equal(t, find(t, s, main).Counts, true)
}

func TestACardLeavesAMemberOnlyWhenTheMoveIsAskedFor(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	robin := add(t, s, "Robin", "")
	held := map[model.Way]int64{card("2222"): sam.ID}
	name, lookBack := "Robyn", model.LookBackYear
	change := model.PersonChange{Name: &name, LookBack: &lookBack, Pays: []model.WayOwner{
		{Way: card("3333"), Person: robin.ID}, {Way: card("2222"), Person: robin.ID},
	}}
	wantTaken := func(err error) {
		t.Helper()
		var taken *model.CardTakenError
		if !errors.As(err, &taken) {
			t.Fatalf("got %v, want a taken card", err)
		}
		equal(t, *taken, model.CardTakenError{Holder: "Sam", Last4: "2222"})
	}

	wantTaken(s.ChangePerson(t.Context(), robin.ID, change))
	_, err := s.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", Last4: "2222"})
	wantTaken(err)
	// Nothing of either request was written.
	equal(t, get[[]model.Person](t)(s.People(t.Context())), []model.Person{alex, sam, robin})
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), held)

	// Their own card again asks nothing.
	must(t, s.ChangePerson(t.Context(), sam.ID, model.PersonChange{Pays: []model.WayOwner{{Way: card("2222"), Person: sam.ID}}}))

	change.Move = true
	must(t, s.ChangePerson(t.Context(), robin.ID, change))
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): robin.ID, card("3333"): robin.ID})
	jamie := get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", Last4: "2222", Move: true}))
	equal(t, get[map[model.Way]int64](t)(s.Owners(t.Context())), map[model.Way]int64{card("2222"): jamie.ID, card("3333"): robin.ID})
}
