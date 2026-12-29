package web

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/view"
)

// countingReader keeps the choice of accounts it is given and saves it, as the reader does.
type countingReader struct {
	*fakeReader
	store interface {
		Count(context.Context, model.CountChoice, func(model.Ledger) model.Kept) error
	}
	choices []model.CountChoice
}

func (c *countingReader) Count(ctx context.Context, choice model.CountChoice, _ model.Visitor) error {
	c.choices = append(c.choices, choice)
	return c.store.Count(ctx, choice, func(model.Ledger) model.Kept { return model.Kept{} })
}

// accountSite is a household with a counted account and two of the admin's that do not count.
func accountSite(t *testing.T) (*site, *countingReader) {
	t.Helper()
	s := household(t)
	reader := &countingReader{fakeReader: s.reader, store: s.store}
	var err error
	s.h, err = New(Parts{
		Store: s.store, Reader: reader, Rates: parity{}, Access: access.New(team, audiences), Site: siteURL, Code: code,
		View: view.New(s.store, func() time.Time { return noon }, view.WithFX(parity{})), Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	must(t, err)
	approve(t, s, "Example Bank", "main", "own", "spare")
	choice := model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}
	must(t, s.store.Count(t.Context(), choice, func(model.Ledger) model.Kept { return model.Kept{} }))
	return s, reader
}

func approve(t *testing.T, s *site, bank string, hashes ...string) {
	t.Helper()
	var accounts []model.Account
	for _, h := range hashes {
		accounts = append(accounts, model.Account{Hash: h, UID: "uid-" + h, Name: h, Currency: "EUR", State: model.AccountOpen})
	}
	_, err := s.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: bank},
		model.Session{ID: "s-" + bank, ValidUntil: noon.AddDate(0, 0, 90), Accounts: accounts})
	must(t, err)
}

// seenBy gives, for each account the person may see, whether it counts and who is ticked.
func seenBy(t *testing.T, s *site, p model.Person) map[string]string {
	t.Helper()
	seen, err := s.store.SeenAccounts(t.Context(), p)
	must(t, err)
	out := map[string]string{}
	for _, a := range seen {
		out[a.Hash] = fmt.Sprint(a.Counts, a.Viewers)
	}
	return out
}

// viewers saves who sees an account, from a page that shows what is so now.
func (s *site) viewers(t *testing.T, account, who string, counts bool, people ...int64) (int, string) {
	t.Helper()
	was, counted := []int64{}, false
	ledger, err := s.store.Ledger(t.Context())
	must(t, err)
	all, err := s.store.People(t.Context())
	must(t, err)
	for _, a := range ledger.Accounts {
		counted = counted || a.Hash == account && a.Counts
		for _, p := range all {
			if a.Hash == account && p.ID != a.Owner && (a.Counts || slices.Contains(a.Viewers, p.ID)) {
				was = append(was, p.ID)
			}
		}
	}
	body, err := json.Marshal(map[string]any{"people": append([]int64{}, people...), "was": was, "counted": counted, "counts": counts})
	must(t, err)
	w := s.do(t, "PUT", "/api/accounts/"+account+"/viewers", who, string(body))
	return w.Code, w.Body.String()
}

func TestTickingThePeopleSharesAnAccountAndCountingItTakesTheQuestion(t *testing.T) {
	t.Parallel()
	s, reader := accountSite(t)
	if code, body := s.viewers(t, "own", alex, false, s.sam.ID); code != http.StatusNoContent || len(reader.choices) != 0 {
		t.Fatalf("ticking: %d %q, %d counts", code, body, len(reader.choices))
	}
	if got := seenBy(t, s, s.sam)["own"]; got != "false []" {
		t.Errorf("Sam sees own as %q", got)
	}
	// Not everyone ticked cannot count.
	code, body := s.viewers(t, "spare", alex, true)
	if code != http.StatusConflict || !strings.Contains(body, string(model.ProblemNotShared)) {
		t.Errorf("counting it unticked: %d %q", code, body)
	}
	// Someone else's change since the page was opened stays.
	must(t, s.store.Count(t.Context(), model.CountChoice{Accounts: []string{"main", "spare"}, Confirmed: []string{"spare"}}, func(model.Ledger) model.Kept { return model.Kept{} }))
	if code, body := s.viewers(t, "own", alex, true, s.sam.ID); code != http.StatusNoContent {
		t.Fatalf("counting: %d %q", code, body)
	}
	if got := seenBy(t, s, s.sam); got["own"] != "true []" || got["spare"] != "true []" || got["main"] != "true []" {
		t.Errorf("after counting own: %v", got)
	}
	// Unticking takes it out of the budget, in one call, and it keeps who is still ticked.
	if code, body := s.viewers(t, "own", alex, false, s.sam.ID); code != http.StatusNoContent {
		t.Fatalf("stopping: %d %q", code, body)
	}
	if got := seenBy(t, s, s.sam); got["own"] != "false []" || got["spare"] != "true []" || len(reader.choices) != 2 {
		t.Errorf("after stopping own: %v after %d counts", got, len(reader.choices))
	}
}

func TestAnAccountIsNotSharedFromAPageThatIsOutOfDate(t *testing.T) {
	t.Parallel()
	s, reader := accountSite(t)
	before := seenBy(t, s, s.alex)
	for _, c := range []struct{ account, body string }{
		// Sam was taken off since, or the account was made to count.
		{"own", `{"people":[SAM],"was":[SAM],"counted":false,"counts":false}`},
		{"own", `{"people":[SAM],"was":[SAM],"counted":false,"counts":true}`},
		{"main", `{"people":[SAM],"was":[],"counted":true,"counts":true}`},
		{"main", `{"people":[],"was":[],"counted":true,"counts":false}`},
		// Everyone was ticked, and it did not count yet.
		{"main", `{"people":[],"was":[SAM],"counted":false,"counts":false}`},
	} {
		w := s.do(t, "PUT", "/api/accounts/"+c.account+"/viewers", alex, strings.ReplaceAll(c.body, "SAM", fmt.Sprint(s.sam.ID)))
		wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
	}
	if after := seenBy(t, s, s.alex); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("it went from %v to %v after %d counts", before, after, len(reader.choices))
	}
}

func TestTheCountingAccountsAreNotSavedFromAPageThatIsOutOfDate(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	choice := model.CountChoice{Accounts: []string{"main", "own"}, Confirmed: []string{"own"}}
	must(t, s.store.Count(t.Context(), choice, func(model.Ledger) model.Kept { return model.Kept{} }))
	before := seenBy(t, s, s.alex)
	// "own" was made to count since the page was drawn, or "spare" stopped counting.
	for _, was := range []string{`["main"]`, `["main","own","spare"]`} {
		w := s.do(t, "PUT", "/api/accounts", alex, `{"accounts":["main","spare"],"confirm":["spare"],"was":`+was+`}`)
		wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
	}
	// A bank was disconnected since, with an account that counted.
	w := s.do(t, "PUT", "/api/accounts", alex, `{"accounts":["main","gone"],"confirm":[],"was":["main","own","gone"]}`)
	wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
	w = s.do(t, "PUT", "/api/accounts", alex, `{"accounts":["main","own","no-such"],"confirm":[],"was":["main","own"]}`)
	wantProblem(t, w, http.StatusNotFound, model.ProblemNotFound)
	wantField(t, s.do(t, "PUT", "/api/accounts", alex, `{"accounts":["main"],"confirm":[]}`), "was")
	if after := seenBy(t, s, s.alex); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("it went from %v to %v", before, after)
	}
	w = s.do(t, "PUT", "/api/accounts", alex, `{"accounts":["main"],"confirm":[],"was":["main","own"]}`)
	if w.Code != http.StatusNoContent {
		t.Errorf("from a page that is up to date: %d %q", w.Code, w.Body.String())
	}
}

func TestAMemberCannotTakeTheirAccountOutOfTheBudgetOrPutItIn(t *testing.T) {
	t.Parallel()
	s, reader := accountSite(t)
	give := func(account string) {
		t.Helper()
		if w := s.do(t, "PUT", "/api/accounts/"+account+"/owner", alex, fmt.Sprintf(`{"person":%d}`, s.sam.ID)); w.Code != http.StatusNoContent {
			t.Fatalf("giving %s: %d %q", account, w.Code, w.Body.String())
		}
	}
	give("main")
	give("own")
	for _, counts := range []bool{false, true} {
		code, body := s.viewers(t, "main", sam, counts)
		if code != http.StatusConflict || !strings.Contains(body, string(model.ProblemCounts)) {
			t.Errorf("unticking with counts %v: %d %q", counts, code, body)
		}
	}
	if code, body := s.viewers(t, "main", sam, true, s.alex.ID); code != http.StatusNoContent {
		t.Errorf("saving it as it is: %d %q", code, body)
	}
	if code, _ := s.viewers(t, "own", sam, true, s.alex.ID); code != http.StatusForbidden {
		t.Errorf("a member counting an account: %d", code)
	}
	if len(reader.choices) != 0 || seenBy(t, s, s.alex)["main"] != "true []" {
		t.Errorf("counts %+v", reader.choices)
	}
}

func TestAnAccountNotOnesOwnAnswersAsAMadeUpOne(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	for _, c := range []struct{ method, path, body, who string }{
		{"GET", "", "", sam},
		{"GET", "/entries", "", sam},
		{"PUT", "/viewers", `{"people":[],"was":[],"counted":false,"counts":false}`, sam},
		{"PUT", "/owner", `{"person":2}`, sam},
		{"PUT", "/viewers", `{"people":[99],"was":[],"counted":false,"counts":false}`, alex},
	} {
		theirs := s.do(t, c.method, "/api/accounts/own"+c.path, c.who, c.body)
		madeUp := s.do(t, c.method, "/api/accounts/no-such"+c.path, c.who, c.body)
		if theirs.Code/100 != 4 || theirs.Code != madeUp.Code || theirs.Body.String() != madeUp.Body.String() || fmt.Sprint(theirs.Header()) != fmt.Sprint(madeUp.Header()) {
			t.Errorf("%s %s: %d %q, made up %d %q", c.method, c.path, theirs.Code, theirs.Body, madeUp.Code, madeUp.Body)
		}
	}
	// A member sees a counted account, and says nothing about who sees it.
	if code, _ := s.viewers(t, "main", sam, true, s.alex.ID); code != http.StatusNotFound {
		t.Errorf("a member ticking on the admin's account: %d", code)
	}
}

func TestTheAccountsAreAnswered(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	var page struct {
		Accounts []struct{ ID string }
		Assets   []any
		LeftOut  []model.LeftOut `json:"left_out"`
	}
	w := s.do(t, "GET", "/api/accounts", sam, "")
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &page) != nil {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if len(page.Accounts) != 1 || page.Accounts[0].ID != "main" || !slices.Equal(page.LeftOut, []model.LeftOut{{ID: "main", Name: "main", Why: "not-read"}}) {
		t.Errorf("Sam gets %s", w.Body.String())
	}
	for path, want := range map[string]int{"/api/accounts/main": http.StatusOK, "/api/accounts/main/entries?before=2027-01-01": http.StatusOK, "/api/accounts/main/entries?before=soon": http.StatusBadRequest} {
		if w := s.do(t, "GET", path, sam, ""); w.Code != want {
			t.Errorf("%s: %d %q", path, w.Code, w.Body.String())
		}
	}
	for field, body := range map[string]string{
		"people": `{"was":[],"counted":false,"counts":false}`, "was": `{"people":[],"counted":false,"counts":false}`,
		"counted": `{"people":[],"was":[],"counts":false}`, "counts": `{"people":[],"was":[],"counted":false}`,
	} {
		w := s.do(t, "PUT", "/api/accounts/own/viewers", alex, body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != field {
			t.Errorf("%s: field %q, want %q", body, got, field)
		}
	}
}

func TestAMemberGivesAnAccountBackToTheAdminAndToNobodyElse(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	jamie, err := s.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackMonth})
	must(t, err)
	give := func(who string, to int64) int {
		return s.do(t, "PUT", "/api/accounts/own/owner", who, fmt.Sprintf(`{"person":%d}`, to)).Code
	}
	giveTo := func(who string) string {
		var page struct {
			GiveTo []model.Face `json:"give_to"`
		}
		w := s.do(t, "GET", "/api/accounts/own", who, "")
		must(t, json.Unmarshal(w.Body.Bytes(), &page))
		var names []string
		for _, f := range page.GiveTo {
			names = append(names, f.Name)
		}
		return strings.Join(names, ",")
	}
	if got := give(alex, s.sam.ID); got != http.StatusNoContent {
		t.Fatalf("giving: %d", got)
	}
	if got := giveTo(sam); got != "Alex" {
		t.Errorf("Sam may give it to %q", got)
	}
	for who, to := range map[string]int64{alex: s.alex.ID, sam: jamie.ID} {
		if got := give(who, to); got != http.StatusNotFound {
			t.Errorf("%s giving it to %d: %d", who, to, got)
		}
	}
	if got := give(sam, s.alex.ID); got != http.StatusNoContent {
		t.Fatalf("giving back: %d", got)
	}
	if got := seenBy(t, s, s.sam); got["own"] != "" {
		t.Errorf("Sam still sees it: %v", got)
	}
	if got := giveTo(alex); got != "Sam,Jamie" {
		t.Errorf("Alex may give it to %q", got)
	}
}

func TestTheAccountsSumsAndMonthsGoOutByTheNamesThePageReads(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	ledger, err := s.store.Ledger(t.Context())
	must(t, err)
	read := model.AccountRead{Account: "main", State: model.AccountOpen, Balance: model.Balance{Amount: 4200}, Entries: []model.Entry{{
		Account: "main", Reference: "one", Status: model.StatusBooked, Amount: 700, Currency: "EUR", BookingDate: model.DateOf(noon),
	}, {
		// The history begins with an earlier month, so that this one is whole.
		Account: "main", Reference: "older", Status: model.StatusBooked, Amount: 1, Currency: "EUR", BookingDate: model.DateOf(noon).AddDays(-10),
	}}}
	for _, a := range ledger.Accounts {
		if a.Hash == "main" {
			read.Ticks = a.Ticks
		}
	}
	_, err = s.store.SaveRead(t.Context(), model.Read{Connection: ledger.Accounts[0].Connection, At: noon, Accounts: []model.AccountRead{read}})
	must(t, err)

	page := s.do(t, "GET", "/api/accounts", sam, "").Body.String()
	for _, want := range []string{`"have":4200`, `"owed":0`, `"net":4200`} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s in %s", want, page)
		}
	}
	if strings.Contains(page, `"total"`) {
		t.Errorf("a total is still sent: %s", page)
	}
	want := fmt.Sprintf(`"months":[{"month":%q,"in":0,"out":700}]`, noon.Format("2006-01"))
	if got := s.do(t, "GET", "/api/accounts/main/entries", sam, "").Body.String(); !strings.Contains(got, want) {
		t.Errorf("no %s in %s", want, got)
	}
}

func TestAChangeThatEndsTheBudgetsTransferIsSavedOnlyOnceAgreedTo(t *testing.T) {
	t.Parallel()
	s, reader := accountSite(t)
	var paid []model.Entry
	for i, day := range []model.Date{"2027-02-10", "2027-02-17", "2027-02-24", "2027-03-03"} {
		paid = append(paid, model.Entry{Account: "main", Reference: fmt.Sprint("pay-", i), Status: model.StatusBooked, Credit: true, Amount: 45000,
			Currency: "EUR", Kind: model.EntryTransfer, BookingDate: day, Debtor: model.Party{Name: "Sample Studio", IBAN: "DE89370400440532013000"}})
	}
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	main := l.Accounts[slices.IndexFunc(l.Accounts, func(a model.Account) bool { return a.Hash == "main" })]
	_, err = s.store.SaveRead(t.Context(), model.Read{Connection: main.Connection, At: noon, Accounts: []model.AccountRead{
		{Account: "main", Ticks: main.Ticks, State: model.AccountOpen, Entries: paid}}})
	must(t, err)
	s.setUp(t)
	l, err = s.store.Ledger(t.Context())
	must(t, err)
	transfers := rules.New(l, noon).Budget().Transfers
	if len(transfers) != 1 {
		t.Fatalf("transfers %+v", transfers)
	}
	must(t, s.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true, Pick: transfers[0].ID}}}}, nil
	}))

	const instead = `{"accounts":["own"],"confirm":["own"],"was":["main"]%s}`
	const beside = `{"accounts":["main","own"],"confirm":["own"],"was":["main"]%s}`
	for _, c := range []struct {
		body, more string
		code       int
		says       string
	}{
		{beside, `,"check":true`, http.StatusOK, `{"loses":false}`},
		{instead, `,"check":true`, http.StatusOK, `{"loses":true}`},
		{instead, ``, http.StatusConflict, string(model.ProblemLosesTransfer)},
	} {
		w := s.do(t, "PUT", "/api/accounts", alex, fmt.Sprintf(c.body, c.more))
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s %s: %d %s, want %d %s", c.body, c.more, w.Code, w.Body, c.code, c.says)
		}
	}
	if len(reader.choices) != 0 {
		t.Fatalf("saved without a yes: %+v", reader.choices)
	}
	s.must204(t, "PUT", "/api/accounts", fmt.Sprintf(beside, ""))
	out := fmt.Sprintf(`{"people":[%d],"was":[%[1]d],"counted":true,"counts":false`, s.sam.ID)
	if w := s.do(t, "PUT", "/api/accounts/main/viewers", alex, out+`}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), string(model.ProblemLosesTransfer)) {
		t.Errorf("on who sees it: %d %s", w.Code, w.Body)
	}
	s.must204(t, "PUT", "/api/accounts/main/viewers", out+`,"agreed":true}`)
	if len(reader.choices) != 2 {
		t.Errorf("%d saves, want 2", len(reader.choices))
	}

	// Disconnecting the bank it comes into, while another bank's account stays.
	approve(t, s, "Sample Bank", "other")
	must(t, s.store.Count(t.Context(), model.CountChoice{Accounts: []string{"main", "other"}, Confirmed: []string{"main", "other"}},
		func(model.Ledger) model.Kept { return model.Kept{} }))
	// Back in, it is read again.
	l, err = s.store.Ledger(t.Context())
	must(t, err)
	main = l.Accounts[slices.IndexFunc(l.Accounts, func(a model.Account) bool { return a.Hash == "main" })]
	_, err = s.store.SaveRead(t.Context(), model.Read{Connection: main.Connection, At: noon, Accounts: []model.AccountRead{
		{Account: "main", Ticks: main.Ticks, State: model.AccountOpen, Entries: paid}}})
	must(t, err)
	bank := fmt.Sprintf("/api/banks/%d", main.Connection)
	if w := s.do(t, "DELETE", bank, alex, `{"check":true}`); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `{"loses":true}`) {
		t.Errorf("checking: %d %s", w.Code, w.Body)
	}
	if w := s.do(t, "DELETE", bank, alex, ""); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), string(model.ProblemLosesTransfer)) {
		t.Errorf("without a yes: %d %s", w.Code, w.Body)
	}
	if slices.Contains(reader.asked(), "disconnect") {
		t.Fatal("disconnected without a yes")
	}
	s.must204(t, "DELETE", bank, `{"agreed":true}`)
	if !slices.Contains(reader.asked(), "disconnect") {
		t.Error("agreed to, and still not disconnected")
	}
}
