package model

import "testing"

func TestTheOtherSideIsTheOneThatIsNotTheAccount(t *testing.T) {
	main := Account{Hash: "main", Holder: "Alex Example", IBAN: "IE29AIBK93115212345678"}
	shop := Party{Name: "Corner Bakery", IBAN: "DE89370400440532013000"}
	me := Party{Name: "ALEX EXAMPLE", IBAN: "IE29 AIBK 9311 5212 3456 78"}
	for name, c := range map[string]struct {
		e    Entry
		want Party
	}{
		"paid":                          {Entry{Creditor: shop, Debtor: me}, shop},
		"money back":                    {Entry{Credit: true, Creditor: shop, Debtor: me}, shop},
		"money back, sides swapped":     {Entry{Credit: true, Creditor: me, Debtor: shop}, shop},
		"to the owner at another bank":  {Entry{Creditor: Party{Name: "Example Alex"}}, Party{Name: "Example Alex"}},
		"money back from nobody named":  {Entry{Credit: true, Creditor: me}, Party{}},
		"from the same account somehow": {Entry{Credit: true, Creditor: me, Debtor: me}, me},
	} {
		if got := main.OtherSide(c.e); got != c.want {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestNamesAndNumbersCompareAsBanksWriteThem(t *testing.T) {
	if !SameName("EXAMPLE  alex", "Alex Example") || SameName("", "") || SameName("Alex", "Alex Example") {
		t.Error("names compare wrongly")
	}
	if !SameNumber("ie29 aibk 9311 5212 3456 78", "IE29AIBK93115212345678") || SameNumber("", "") {
		t.Error("numbers compare wrongly")
	}
}

func TestAMarkStandsForANumberWithinOneAccountOnly(t *testing.T) {
	a := MarkNumber("savings", "IE29 AIBK 9311 5212 3456 78")
	if a != MarkNumber("savings", "ie29aibk93115212345678") || a == MarkNumber("main", "IE29AIBK93115212345678") || MarkNumber("savings", " ") != "" {
		t.Error("marks compare wrongly")
	}
}
