package prices

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
)

const (
	closeReply = `{"Time Series (Daily)":{"2027-02-09":{"4. close":"138.2000"}}}`
	rateLimit  = `{"Information":"Our standard API rate limit is 25 requests per day."}`
	unknown    = `{"Error Message":"Invalid API call."}`
	refused    = `{"Error Message":"the parameter apikey is invalid or missing."}`
)

// rig is a service over a real store and a source that answers as the test says.
type rig struct {
	*Service
	t    *testing.T
	dir  string
	db   *store.Store
	url  string
	log  bytes.Buffer
	held int

	mu    sync.Mutex
	now   time.Time
	calls []string    // function and symbol or term of each call
	at    []time.Time // when each arrived
	reply func(url.Values) string
	asked chan struct{}
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, dir: t.TempDir(), now: noon, asked: make(chan struct{}, 100)}
	r.reply = func(url.Values) string { return closeReply }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		r.mu.Lock()
		r.calls = append(r.calls, q.Get("function")+" "+q.Get("symbol")+q.Get("keywords"))
		r.at = append(r.at, time.Now())
		body := r.reply(q)
		r.mu.Unlock()
		_, _ = io.WriteString(w, body)
		r.asked <- struct{}{}
	}))
	t.Cleanup(srv.Close)
	r.url = srv.URL
	db, err := store.Open(context.Background(), r.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	r.db = db
	r.restart()
	return r
}

func (r *rig) restart() {
	r.Service = New(r.db, r.url, func() time.Time { return r.now }, slog.New(slog.NewTextHandler(&r.log, nil)))
	r.pace = 0
}

func (r *rig) keyed() *rig {
	r.t.Helper()
	if err := r.db.SetPriceKey(context.Background(), model.PriceKey{Key: testKey, State: model.KeyUntried}); err != nil {
		r.t.Fatal(err)
	}
	return r
}

// hold puts an asset of symbol straight into the database, made a day before noon.
func (r *rig) hold(symbols ...string) {
	r.t.Helper()
	r.holdFrom(noon.Add(-24*time.Hour), symbols...)
}

func (r *rig) holdFrom(made time.Time, symbols ...string) {
	r.t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(r.dir, "budget.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, s := range symbols {
		r.held++
		_, err := db.Exec(`INSERT INTO assets (id, owner, kind, name, symbol, currency, set_on, created)
			VALUES (?, 1, 'shares', 'Example Bond Fund', ?, 'EUR', '2027-02-09', ?)`,
			fmt.Sprint(r.held), s, made.UnixMicro())
		if err != nil {
			r.t.Fatal(err)
		}
	}
}

// give passes an asset to another person.
func (r *rig) give(asset string, person int64) {
	r.t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(r.dir, "budget.db")+"?_pragma=busy_timeout(10000)")
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`UPDATE assets SET owner = ? WHERE id = ?`, person, asset); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) made() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

// looked is made without the calls for price history, which follow the looks for prices.
func (r *rig) looked() []string {
	return slices.DeleteFunc(r.made(), func(call string) bool {
		return strings.HasPrefix(call, "TIME_SERIES_WEEKLY") || strings.HasPrefix(call, "TIME_SERIES_MONTHLY")
	})
}

func (r *rig) row(symbol string) model.PriceRow {
	r.t.Helper()
	rows, err := r.db.HeldSymbols(context.Background(), noon.AddDate(1, 0, 0))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, row := range rows {
		if row.Symbol == symbol {
			return row
		}
	}
	r.t.Fatalf("%s is not held: %+v", symbol, rows)
	return model.PriceRow{}
}

func (r *rig) state() model.KeyState {
	r.t.Helper()
	st, err := r.Status(context.Background())
	if err != nil {
		r.t.Fatal(err)
	}
	return st.State
}

func (r *rig) known(symbol string) {
	r.t.Helper()
	l := model.Listing{Symbol: symbol, Currency: "EUR"}
	if err := r.db.SavePrice(context.Background(), model.PriceRow{Listing: l}); err != nil {
		r.t.Fatal(err)
	}
}

func TestTheLoopWithNothingHeldStillAsksOnceADay(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.pass(context.Background())
	r.now = noon.Add(5 * time.Hour)
	r.pass(context.Background())
	if got := r.made(); !slices.Equal(got, []string{"TIME_SERIES_DAILY IBM"}) {
		t.Fatalf("on the first day, asked %v", got)
	}
	st, err := r.Status(context.Background())
	if err != nil || st.State != model.KeyWorking || st.LookedUp == nil || *st.LookedUp != "2027-02-10" {
		t.Fatalf("got %+v, %v", st, err)
	}
	// Before 06:00 the day before still counts.
	r.now = time.Date(2027, 2, 11, 5, 0, 0, 0, time.UTC)
	r.pass(context.Background())
	r.now = time.Date(2027, 2, 11, 6, 0, 0, 0, time.UTC)
	r.pass(context.Background())
	if got := r.made(); len(got) != 2 {
		t.Fatalf("by the next morning, asked %v", got)
	}
}

// closes answers a search with EXBF.AMS in euros and anything else with one close.
func closes(day, price string) func(url.Values) string {
	return func(q url.Values) string {
		if q.Get("function") == "SYMBOL_SEARCH" {
			return `{"bestMatches":[{"1. symbol":"EXBF.AMS","8. currency":"EUR"}]}`
		}
		return fmt.Sprintf(`{"Time Series (Daily)":{%q:{"4. close":%q}}}`, day, price)
	}
}

func down(url.Values) string { return "down" }

// shown is the day and the price of each holding, oldest first; empty for one with no price yet.
func (r *rig) shown() []string {
	r.t.Helper()
	return r.shownTo(1)
}

func (r *rig) shownTo(person int64) []string {
	r.t.Helper()
	all, err := r.db.Assets(context.Background(), model.Person{ID: person})
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, a := range all {
		if a.Quote == nil || a.Quote.Price == 0 {
			out = append(out, "")
			continue
		}
		out = append(out, fmt.Sprintf("%s %d", a.Quote.Day, a.Quote.Price/1_000_000))
	}
	return out
}

func TestAHoldingAddedLaterNeverMovesThePriceOfAnOlderOne(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		morning func(url.Values) string
		older   string
	}{
		"yesterday's close came out late": {closes("2027-02-08", "140"), "2027-02-08 140"},
		"the source was down":             {down, ""},
	} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.hold("EXBF.AMS")
		r.reply = c.morning
		r.now = time.Date(2027, 2, 10, 6, 0, 0, 0, time.UTC)
		r.pass(ctx)
		r.reply = closes("2027-02-09", "150")
		r.now = time.Date(2027, 2, 10, 15, 0, 0, 0, time.UTC)
		r.pass(ctx)
		r.holdFrom(r.now, "EXBF.AMS")
		r.now = r.now.Add(time.Minute)
		r.pass(ctx)
		if got := r.shown(); !slices.Equal(got, []string{c.older, "2027-02-09 150"}) {
			t.Errorf("%s: that day shows %q", name, got)
		}
		r.reply = closes("2027-02-10", "160")
		r.now = noon.Add(24 * time.Hour)
		r.pass(ctx)
		if got := r.shown(); !slices.Equal(got, []string{"2027-02-10 160", "2027-02-10 160"}) {
			t.Errorf("%s: the next day shows %q", name, got)
		}
	}
}

func TestAHoldingWhoseFirstLookFailedGetsNothingFromOneAddedAfterIt(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.reply = down
	r.holdFrom(noon.Add(time.Minute), "EXBF.AMS")
	r.now = noon.Add(2 * time.Minute)
	r.pass(ctx)
	r.reply = closes("2027-02-09", "150")
	r.holdFrom(r.now, "EXBF.AMS")
	for range 3 {
		r.now = r.now.Add(time.Minute)
		r.pass(ctx)
	}
	if got := r.shown(); !slices.Equal(got, []string{"", "2027-02-09 150"}) {
		t.Fatalf("that day shows %q", got)
	}
	r.now = noon.Add(24 * time.Hour)
	r.pass(ctx)
	if got := r.shown(); !slices.Equal(got, []string{"2027-02-09 150", "2027-02-09 150"}) {
		t.Fatalf("the next day shows %q", got)
	}
}

func TestARoundsLateAnswerIsNotGivenToAHoldingAddedSinceItBegan(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXBF.AMS")
	r.known("EXBF.AMS")
	r.reply = bursting(1)
	r.pass(ctx) // came too soon, so the round asks for it again a minute later
	r.holdFrom(noon.Add(time.Second), "EXBF.AMS")
	asked := 0
	r.reply = func(q url.Values) string {
		if asked++; asked > 1 {
			return "down"
		}
		return closes("2027-02-09", "150")(q)
	}
	r.now = noon.Add(time.Minute)
	r.pass(ctx)
	if got := r.shown(); !slices.Equal(got, []string{"2027-02-09 150", ""}) {
		t.Fatalf("shows %q", got)
	}
}

func TestHoldingsAddedBeforeTheRoundLeaveItTheLookupsItNeeds(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXBF.AMS", "EXBF.AMS")
	r.reply = closes("2027-02-09", "150")
	r.pass(ctx)
	// The day's lookups start again at midnight, six hours before the round.
	r.now = time.Date(2027, 2, 11, 1, 0, 0, 0, time.UTC)
	for i := range 14 {
		r.holdFrom(r.now, fmt.Sprintf("EX%02d.DEX", i))
	}
	day, price := "2027-02-09", "150"
	r.reply = func(q url.Values) string {
		return strings.ReplaceAll(closes(day, price)(q), "EXBF.AMS", q.Get("keywords"))
	}
	for range 3 {
		r.now = r.now.Add(time.Minute)
		r.pass(ctx)
	}
	if got := r.shown(); got[2] == "" {
		t.Fatalf("none of those added was looked up: %q", got)
	}
	day, price = "2027-02-10", "160"
	r.now = time.Date(2027, 2, 11, 6, 0, 0, 0, time.UTC)
	r.pass(ctx)
	if got := r.shown(); got[0] != "2027-02-10 160" {
		t.Fatalf("after the round, the older holding shows %q", got[0])
	}
}

func TestOnlyTheRoundAndTheAdminChangeWhatTheAdminIsTold(t *testing.T) {
	t.Parallel()
	for name, reply := range map[string]string{"answered": closeReply, "refused": refused, "used up": rateLimit} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.pass(ctx) // today's round
		r.reply = func(url.Values) string { return "down" }
		if _, err := r.SetKey(ctx, testKey); err != nil {
			t.Fatal(err)
		}
		r.reply = func(url.Values) string { return reply }
		r.holdFrom(noon, "EXBF.AMS")
		r.known("EXBF.AMS")
		r.pass(ctx)
		if got := r.state(); got != model.KeyUntried {
			t.Errorf("%s to an added holding: %s", name, got)
		}
		_, _ = r.Search(ctx, "EXBD")
		if got := r.state(); got != model.KeyUntried {
			t.Errorf("%s to a person's search: %s", name, got)
		}
		r.reply = func(url.Values) string { return closeReply }
		r.now = noon.Add(24 * time.Hour)
		r.pass(ctx)
		if got := r.state(); got != model.KeyWorking {
			t.Errorf("%s: after the next round, %s", name, got)
		}
	}
}

func TestAKeyRefusedDuringTheDayIsAskedOnceAndAgainByTheNextRound(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.reply = func(url.Values) string { return refused }
	r.holdFrom(noon, "EXBF.AMS")
	r.known("EXBF.AMS")
	for range 3 {
		r.pass(ctx)
	}
	if got := len(r.made()); got != 2 {
		t.Fatalf("made %d calls", got)
	}
	r.now = noon.Add(24 * time.Hour)
	r.pass(ctx)
	r.pass(ctx)
	if len(r.made()) != 3 || r.state() != model.KeyRefused {
		t.Fatalf("made %d calls, %s", len(r.made()), r.state())
	}
}

func TestHoldingsAddedUnderARefusedKeyArePricedOnceTheAdminSavesAGoodOne(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.holdFrom(noon, "EXBF.AMS", "EXBF.AMS", "EXBF.AMS")
	r.reply = func(url.Values) string { return refused }
	for range 2 {
		r.pass(ctx)
	}
	if got := r.made(); len(got) != 2 || r.state() != model.KeyWorking {
		t.Fatalf("under the refused key, asked %v and told the admin %s", got, r.state())
	}
	r.reply = closes("2027-02-09", "150")
	if _, err := r.SetKey(ctx, "another"); err != nil {
		t.Fatal(err)
	}
	r.pass(ctx)
	if got := r.shown(); !slices.Equal(got, []string{"2027-02-09 150", "2027-02-09 150", "2027-02-09 150"}) {
		t.Fatalf("shows %q", got)
	}
}

func TestAKeyTheNextRoundFindsGoodIsUsedForHoldingsAddedAfterIt(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.holdFrom(noon, "EXBF.AMS")
	r.reply = func(url.Values) string { return refused }
	r.pass(ctx)
	r.reply = closes("2027-02-10", "160")
	r.now = noon.Add(24 * time.Hour)
	r.pass(ctx)
	r.holdFrom(r.now, "EXBF.AMS")
	r.pass(ctx)
	if got := r.shown(); !slices.Equal(got, []string{"2027-02-10 160", "2027-02-10 160"}) {
		t.Fatalf("shows %q", got)
	}
}

func TestAFirstLookThatIsTooSoonIsTriedOnceMore(t *testing.T) {
	t.Parallel()
	for tooSoon, want := range map[int]string{1: "2027-02-09 138", 2: ""} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.pass(ctx)
		r.remember(1, lookup{Listing: model.Listing{Symbol: "EXBF.AMS", Currency: "EUR"}})
		r.holdFrom(noon, "EXBF.AMS")
		r.reply = bursting(tooSoon)
		for range 4 {
			r.pass(ctx)
		}
		if got := r.shown(); !slices.Equal(got, []string{want}) || len(r.looked()) != 3 {
			t.Errorf("too soon %d times: shows %q after %v", tooSoon, got, r.looked())
		}
	}
}

func TestARoundCaughtUpAfterMidnightLeavesTheNextOneItsLookups(t *testing.T) {
	t.Parallel()
	for _, held := range []int{7, 15} {
		r := newRig(t).keyed()
		for i := range held {
			symbol := fmt.Sprintf("EX%02d.DEX", i)
			r.hold(symbol)
			r.known(symbol)
		}
		// at makes a few looks from then on, and says how many holdings show the close of that day.
		at := func(now time.Time, day string) (n int) {
			r.reply = closes(day, "150")
			for i := range 3 {
				r.now = now.Add(time.Duration(i) * time.Minute)
				r.pass(context.Background())
			}
			for _, got := range r.shown() {
				if got == day+" 150" {
					n++
				}
			}
			return n
		}
		late := at(time.Date(2027, 2, 11, 0, 30, 0, 0, time.UTC), "2027-02-09")
		if held == 7 && late != held || r.state() != model.KeyWorking {
			t.Errorf("%d held: the late round priced %d, and the key is %s", held, late, r.state())
		}
		// The one look that tried the key may cost the next round one.
		if got := at(time.Date(2027, 2, 11, 6, 0, 0, 0, time.UTC), "2027-02-10"); got < held-1 {
			t.Errorf("%d held: the next round priced %d", held, got)
		}
		at(time.Date(2027, 2, 12, 0, 0, 0, 0, time.UTC), "2027-02-10")
		if got := at(time.Date(2027, 2, 12, 6, 0, 0, 0, time.UTC), "2027-02-11"); got != held {
			t.Errorf("%d held: the round after that priced %d", held, got)
		}
	}
}

func TestLookedUpIsTheDayTheDailyRoundLastBroughtAPrice(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	day := func() model.Date {
		t.Helper()
		st, err := r.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if st.LookedUp == nil {
			return ""
		}
		return *st.LookedUp
	}
	// Before 06:00 the round is still the day before's.
	r.now = time.Date(2027, 2, 10, 5, 0, 0, 0, time.UTC)
	r.reply = closes("2027-02-08", "140")
	r.pass(ctx)
	if got := day(); got != "2027-02-09" {
		t.Fatalf("before 06:00, %q", got)
	}
	r.now = noon
	r.reply = func(url.Values) string { return closeReply }
	r.pass(ctx)
	r.now = noon.Add(24 * time.Hour)
	r.reply = listed
	if _, err := r.Price(ctx, "EXBD.LON"); err != nil {
		t.Fatal(err)
	}
	if got := day(); got != "2027-02-10" {
		t.Fatalf("after a pick on the next day, %q", got)
	}
	r.pass(ctx)
	if got := day(); got != "2027-02-11" {
		t.Fatalf("after that day's round, %q", got)
	}
	// Holdings added during a day whose round has run, one priced and one that fails, even over a restart.
	r.restart()
	r.holdFrom(r.now, "EXBD.LON")
	r.pass(ctx)
	r.reply = func(url.Values) string { return unknown }
	r.holdFrom(r.now, "EXAGONE.DEX")
	r.pass(ctx)
	if got := day(); got != "2027-02-11" {
		t.Fatalf("after additions, %q", got)
	}
	// A round that brings no price leaves the day of the last one that did.
	r.now = noon.Add(48 * time.Hour)
	r.pass(ctx)
	if got := day(); got != "2027-02-11" {
		t.Fatalf("after a failed round, %q", got)
	}
}

func TestARoundAskedAgainLaterInTheDayTellsTheAdminItsAnswer(t *testing.T) {
	t.Parallel()
	for reply, want := range map[string]struct {
		state model.KeyState
		dated bool
	}{closeReply: {model.KeyWorking, true}, refused: {model.KeyRefused, false}} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.reply = down
		if _, err := r.SetKey(ctx, testKey); err != nil {
			t.Fatal(err)
		}
		r.reply = bursting(1)
		r.pass(ctx) // came too soon, so the round asks again on a later look
		if st, err := r.Status(ctx); err != nil || st.State != model.KeyUntried || st.LookedUp != nil {
			t.Fatalf("with no price yet: %+v, %v", st, err)
		}
		r.reply = func(url.Values) string { return reply }
		r.pass(ctx)
		if st, err := r.Status(ctx); err != nil || st.State != want.state || (st.LookedUp != nil) != want.dated {
			t.Errorf("after %s: %+v, %v", reply, st, err)
		}
	}
}

func TestWhatIsHeldNeverChangesWhatPeopleAreRefused(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	for i := range 20 {
		symbol := fmt.Sprintf("EX%02d.DEX", i)
		r.hold(symbol)
		r.known(symbol)
	}
	r.pass(context.Background())
	if got := len(r.made()); got != 15 {
		t.Fatalf("the loop made %d calls", got)
	}
	if got := r.state(); got != model.KeyWorking {
		t.Fatalf("with only the loop's share gone the key is %s", got)
	}
	r.restart()
	r.pass(context.Background())
	// Those the share did not reach were never asked.
	if got := r.row("EX19.DEX"); !got.AskedAt.IsZero() {
		t.Fatalf("got %+v", got)
	}
	r.reply = func(url.Values) string { return `{"bestMatches":[]}` }
	for range 10 {
		if _, err := r.Search(context.Background(), "EXBD"); err != nil {
			t.Fatal(err)
		}
	}
	_, err := r.Search(context.Background(), "EXBD")
	r.pass(context.Background())
	if !errors.Is(err, model.ErrNoLookups) || len(r.made()) != 25 || r.state() != model.KeyWorking {
		t.Fatalf("got %v after %d calls, %s", err, len(r.made()), r.state())
	}
}

func TestASymbolTheSourceDroppedIsAskedOnceADay(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXAGONE.DEX", "EXBF.AMS")
	r.known("EXAGONE.DEX")
	r.known("EXBF.AMS")
	r.reply = func(q url.Values) string {
		if q.Get("symbol") == "EXAGONE.DEX" {
			return unknown
		}
		return closeReply
	}
	for range 4 {
		r.pass(context.Background())
		r.now = r.now.Add(time.Hour)
	}
	if got := r.looked(); !slices.Equal(got, []string{"TIME_SERIES_DAILY EXAGONE.DEX", "TIME_SERIES_DAILY EXBF.AMS"}) {
		t.Fatalf("asked %v", got)
	}
	if r.row("EXBF.AMS").Price != 138_200_000 {
		t.Fatalf("got %+v", r.row("EXBF.AMS"))
	}
}

func TestARateLimitAnswerEndsTheDay(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX", "EXB.DEX")
	r.known("EXA.DEX")
	r.known("EXB.DEX")
	r.reply = func(url.Values) string { return rateLimit }
	r.pass(context.Background())
	_, err := r.Search(context.Background(), "EXBD")
	r.pass(context.Background())
	if !errors.Is(err, model.ErrNoLookups) || len(r.made()) != 1 || r.state() != model.KeyUsedUp {
		t.Fatalf("got %v after %v, %s", err, r.made(), r.state())
	}
}

const bondSearch = `{"bestMatches":[{"1. symbol":"EXBD.LON","2. name":"Example Bond Fund","4. region":"United Kingdom","8. currency":"GBX"}]}`

// listed answers searches with bondSearch and anything else with a close.
func listed(q url.Values) string {
	if q.Get("function") == "SYMBOL_SEARCH" {
		return bondSearch
	}
	return closeReply
}

// search is a person's search, which the service remembers.
func (r *rig) search() {
	r.t.Helper()
	r.reply = listed
	if _, err := r.Search(context.Background(), "EXBD"); err != nil {
		r.t.Fatal(err)
	}
}

// bursting answers the first n calls as too close together.
func bursting(n int) func(url.Values) string {
	return func(url.Values) string {
		if n > 0 {
			n--
			return `{"Information":"` + burst + `"}`
		}
		return closeReply
	}
}

func TestTheLoopAsksATooSoonSymbolOnceMoreOnALaterLook(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX", "EXB.DEX")
	r.known("EXA.DEX")
	r.known("EXB.DEX")
	r.reply = bursting(1)
	r.pass(context.Background())
	if len(r.made()) != 1 || !r.row("EXA.DEX").AskedAt.IsZero() || r.state() == model.KeyUsedUp {
		t.Fatalf("made %v, %s, %+v", r.made(), r.state(), r.row("EXA.DEX"))
	}
	r.pass(context.Background())
	if r.row("EXA.DEX").Price == 0 || r.row("EXB.DEX").Price == 0 {
		t.Fatalf("made %v", r.made())
	}
}

func TestASymbolThatIsAlwaysTooSoonCostsTwoLookupsADay(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX")
	r.known("EXA.DEX")
	r.reply = bursting(100)
	for range 5 {
		r.pass(context.Background())
	}
	if got := len(r.made()); got != 2 {
		t.Fatalf("made %d calls", got)
	}
}

func TestAPickThatIsTooSoonIsTriedOnceMore(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.search()
	r.reply = bursting(1)
	got, err := r.Price(context.Background(), "EXBD.LON")
	if err != nil || got.Price != 1_382_000 || len(r.made()) != 3 {
		t.Fatalf("got %+v, %v after %v", got, err, r.made())
	}
	r.reply = bursting(2)
	if _, err := r.Price(context.Background(), "EXBD.LON"); !errors.Is(err, model.ErrTooSoon) || len(r.made()) != 5 || r.state() == model.KeyUsedUp {
		t.Fatalf("got %v after %v", err, r.made())
	}
}

func TestCallsAreSpacedWhoeverMakesThem(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.pace = 200 * time.Millisecond
	r.hold("EXA.DEX", "EXB.DEX")
	r.known("EXA.DEX")
	r.known("EXB.DEX")
	r.reply = replies(days3, weeks, months)
	ctx := context.Background()
	done := make(chan struct{})
	go func() { r.pass(ctx); close(done) }()
	<-r.asked // the loop is under way
	if _, err := r.Search(ctx, "EXBD"); err != nil {
		t.Fatal(err)
	}
	<-done
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.at) != 3+4 { // each holding's history too
		t.Fatalf("made %v", r.calls)
	}
	for i := 1; i < len(r.at); i++ {
		if gap := r.at[i].Sub(r.at[i-1]); gap < r.pace {
			t.Errorf("%s came %v after %s", r.calls[i], gap, r.calls[i-1])
		}
	}
}

func TestAWeekOfFailuresKeepsThePriceAndItsDayAndLogsNothingPrivate(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXBF.AMS")
	r.known("EXBF.AMS")
	r.pass(context.Background())
	r.reply = func(url.Values) string { return `{"Note":"` + testKey + ` EXBF.AMS is down"}` }
	for range 7 {
		r.now = r.now.Add(24 * time.Hour)
		r.pass(context.Background())
	}
	got := r.row("EXBF.AMS")
	if got.Price != 138_200_000 || got.Day != "2027-02-09" || !got.AnsweredAt.Equal(roundStart(noon)) || !got.AskedAt.Equal(r.now) {
		t.Fatalf("got %+v", got)
	}
	if log := r.log.String(); log == "" || strings.Contains(log, testKey) || strings.Contains(log, "EXBD") {
		t.Fatalf("logged %q", log)
	}
}

func TestARefusedKeyStopsTheLoopAndLeavesTheSymbolDue(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX", "EXB.DEX")
	r.known("EXA.DEX")
	r.known("EXB.DEX")
	r.reply = func(url.Values) string { return refused }
	r.pass(context.Background())
	r.pass(context.Background())
	if len(r.made()) != 1 || r.state() != model.KeyRefused || !r.row("EXA.DEX").AskedAt.IsZero() {
		t.Fatalf("made %v, %s, %+v", r.made(), r.state(), r.row("EXA.DEX"))
	}
}

func TestASymbolAddedWithoutAPickIsPricedInPounds(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXBD.LON")
	r.reply = func(q url.Values) string {
		if q.Get("function") == "SYMBOL_SEARCH" {
			return `{"bestMatches":[{"1. symbol":"EXBD.LON","2. name":"Example Bond Fund","4. region":"United Kingdom","8. currency":"GBX"}]}`
		}
		return closeReply
	}
	r.pass(context.Background())
	if got := r.row("EXBD.LON"); got.Price != 1_382_000 || got.Currency != "GBX" {
		t.Fatalf("got %+v", got)
	}
}

func TestAPickWithNoLookupsLeftStillTellsTheLoopItsCurrency(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.pass(context.Background()) // the stand-in, while nothing is held
	alex := model.Asking(context.Background(), model.Person{ID: 1})
	r.reply = listed
	if _, err := r.Search(alex, "EXBD"); err != nil {
		t.Fatal(err)
	}
	for range 9 {
		if _, err := r.db.TakeLookup(context.Background(), "2027-02-10", false); err != nil {
			t.Fatal(err)
		}
	}
	_, err := r.Price(alex, "EXBD.LON")
	r.holdFrom(noon, "EXBD.LON")
	r.pass(context.Background())
	if !errors.Is(err, model.ErrNoLookups) || !slices.Equal(r.looked()[2:], []string{"TIME_SERIES_DAILY EXBD.LON"}) || !slices.Equal(r.shown(), []string{"2027-02-09 1"}) {
		t.Fatalf("got %v, %v, %q", err, r.looked(), r.shown())
	}
}

func TestAPickGivesTheCloseInTheCurrencyTheSourceListsItIn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		searched bool
		calls    []string
	}{
		"just searched for":  {true, []string{"SYMBOL_SEARCH EXBD", "TIME_SERIES_DAILY EXBD.LON"}},
		"never searched for": {false, []string{"SYMBOL_SEARCH EXBD.LON", "TIME_SERIES_DAILY EXBD.LON"}},
	} {
		r := newRig(t).keyed()
		r.reply = listed
		if c.searched {
			r.search()
		}
		got, err := r.Price(context.Background(), "EXBD.LON")
		want := model.Quote{Price: 1_382_000, Currency: "GBP", Day: "2027-02-09"}
		if err != nil || got != want || !slices.Equal(r.made(), c.calls) {
			t.Errorf("%s: got %+v, %v after %v", name, got, err, r.made())
		}
	}
}

func TestAPickLeavesThePriceOthersSeeAsItWas(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.reply = listed
	r.hold("EXBD.LON")
	r.pass(context.Background())
	before := r.row("EXBD.LON")
	r.now = noon.Add(24 * time.Hour)
	r.reply = func(q url.Values) string {
		if q.Get("function") == "SYMBOL_SEARCH" {
			return strings.Replace(bondSearch, "GBX", "GBP", 1)
		}
		return `{"Time Series (Daily)":{"2027-02-10":{"4. close":"150.0000"}}}`
	}
	got, err := r.Price(context.Background(), "EXBD.LON")
	if err != nil || got.Day != "2027-02-10" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if after := r.row("EXBD.LON"); before.Price == 0 || after != before {
		t.Fatalf("was %+v, is %+v", before, after)
	}
}

func TestASymbolTheSourceDoesNotListIsUnknown(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.reply = listed
	_, err := r.Price(context.Background(), "EXBD")
	if !errors.Is(err, model.ErrUnknownSymbol) || !slices.Equal(r.made(), []string{"SYMBOL_SEARCH EXBD"}) {
		t.Fatalf("got %v after %v", err, r.made())
	}
}

func TestTheOldestListingSearchedForIsForgottenFirst(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	var matches []string
	for i := range remembered + 1 {
		matches = append(matches, fmt.Sprintf(`{"1. symbol":"EX%d.DEX","8. currency":"EUR"}`, i))
	}
	r.reply = func(q url.Values) string {
		if q.Get("function") == "SYMBOL_SEARCH" {
			return `{"bestMatches":[` + strings.Join(matches, ",") + `]}`
		}
		return closeReply
	}
	ctx := context.Background()
	if _, err := r.Search(ctx, "EX"); err != nil {
		t.Fatal(err)
	}
	// In this order, as looking the forgotten one up forgets the next.
	for _, c := range []struct {
		symbol string
		calls  int
	}{{"EX1.DEX", 1}, {"EX0.DEX", 2}} {
		symbol, calls := c.symbol, c.calls
		before := len(r.made())
		if _, err := r.Price(ctx, symbol); err != nil || len(r.made())-before != calls {
			t.Errorf("%s: %v, asked %v", symbol, err, r.made()[before:])
		}
	}
}

func TestWhatOnePersonLooksUpSparesNobodyElseALookup(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.reply = listed
	alex, sam := model.Asking(ctx, model.Person{ID: 1}), model.Asking(ctx, model.Person{ID: 2})
	if _, err := r.Search(sam, "EXBD"); err != nil {
		t.Fatal(err)
	}
	// asked says how many calls the source gets from here on.
	asked := func(do func()) int {
		before := len(r.looked())
		do()
		return len(r.looked()) - before
	}
	price := func(who context.Context) func() {
		return func() {
			if _, err := r.Price(who, "EXBD.LON"); err != nil {
				t.Fatal(err)
			}
		}
	}
	r.holdFrom(noon, "EXBD.LON") // person 1's
	if n := asked(func() { r.pass(ctx) }); n != 2 {
		t.Errorf("the first look at what another searched for asked %d times", n)
	}
	if n := asked(price(alex)); n != 2 {
		t.Errorf("a pick of what another searched for asked %d times", n)
	}
	if n := asked(price(sam)); n != 1 {
		t.Errorf("a pick of one's own search asked %d times", n)
	}
	for i := range remembered {
		r.remember(1, lookup{Listing: model.Listing{Symbol: fmt.Sprintf("EX%d.DEX", i)}})
	}
	if n := asked(price(sam)); n != 1 {
		t.Errorf("after another's many searches, a pick of one's own asked %d times", n)
	}
}

func TestAHoldingGetsThePriceItsOwnerWasShownWithNoSecondLookup(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.reply = closes("2027-02-09", "150")
	alex, sam := model.Asking(ctx, model.Person{ID: 1}), model.Asking(ctx, model.Person{ID: 2})
	// add gives person 1 a holding, as soon as which the app asks for the price they were shown.
	add := func() {
		t.Helper()
		r.holdFrom(r.now, "EXBF.AMS")
		if err := r.KeepShown(alex); err != nil {
			t.Fatal(err)
		}
	}
	pick := func(who context.Context) {
		t.Helper()
		if _, err := r.Price(who, "EXBF.AMS"); err != nil {
			t.Fatal(err)
		}
	}
	pick(sam)
	add()
	if got := r.shown(); !slices.Equal(got, []string{""}) {
		t.Fatalf("shown another's price: %q", got)
	}
	pick(alex)
	before := len(r.looked())
	if err := r.KeepShown(sam); err != nil || r.shown()[0] != "" {
		t.Fatalf("another's request priced it: %q, %v", r.shown(), err)
	}
	add()
	r.pass(ctx)
	if got := r.shown(); !slices.Equal(got, []string{"2027-02-09 150", "2027-02-09 150"}) || len(r.looked()) != before {
		t.Fatalf("shows %q after %v", got, r.looked()[before:])
	}
	r.now = r.now.Add(shownFor)
	add()
	if got := r.shown(); got[2] != "" {
		t.Fatalf("a day later shows %q", got[2])
	}
}

func TestAHoldingAddedElsewhereGetsTheShownPriceAtTheNextLook(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.pass(ctx)
	r.reply = closes("2027-02-09", "150")
	if _, err := r.Price(model.Asking(ctx, model.Person{ID: 1}), "EXBF.AMS"); err != nil {
		t.Fatal(err)
	}
	// As when the day's lookups are used up.
	if err := r.db.EndLookups(ctx, model.DateOf(r.now)); err != nil {
		t.Fatal(err)
	}
	r.holdFrom(r.now, "EXBF.AMS")
	r.pass(ctx)
	if got := r.shown(); !slices.Equal(got, []string{"2027-02-09 150"}) {
		t.Fatalf("shows %q", got)
	}
}

func TestAKeyIsKeptOnlyIfTheSourceDoesNotRefuseIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	if _, err := r.Search(ctx, "EXBD"); !errors.Is(err, model.ErrNoPriceKey) || r.On(ctx) || r.state() != model.KeyNone {
		t.Fatalf("with no key got %v", err)
	}
	if st, err := r.SetKey(ctx, " "+testKey+"\n"); err != nil || st.State != model.KeyWorking || st.LookedUp != nil {
		t.Fatalf("got %+v, %v", st, err)
	}
	r.reply = func(url.Values) string { return refused }
	_, err := r.SetKey(ctx, "wrong")
	if k, _ := r.db.PriceKey(ctx); !errors.Is(err, model.ErrKeyRefused) || k.Key != testKey {
		t.Fatalf("got %v, kept %q", err, k.Key)
	}
	r.reply = func(url.Values) string { return "not an answer" }
	st, err := r.SetKey(ctx, "other")
	if k, _ := r.db.PriceKey(ctx); err != nil || st.State != model.KeyUntried || k.Key != "other" {
		t.Fatalf("unreachable: got %+v, %v, kept %q", st, err, k.Key)
	}
	if err := r.RemoveKey(ctx); err != nil || r.On(ctx) || r.state() != model.KeyNone {
		t.Fatalf("after removing: %v", err)
	}
}

func TestAHoldingAddedAfterItsPickIsPricedAtTheNextLook(t *testing.T) {
	t.Parallel()
	// The pick learns the listing but gets no price, which is left for the look at the holding.
	unpriced := func(q url.Values) string {
		if q.Get("function") == "SYMBOL_SEARCH" {
			return bondSearch
		}
		return unknown
	}
	for name, c := range map[string]struct {
		reply string
		shown string
	}{
		"priced": {closeReply, "2027-02-09 1"},
		"failed": {unknown, ""},
	} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.pass(ctx) // the stand-in, while nothing is held
		r.reply = unpriced
		if _, err := r.Price(model.Asking(ctx, model.Person{ID: 1}), "EXBD.LON"); !errors.Is(err, model.ErrUnknownSymbol) {
			t.Fatalf("%s: the pick got %v", name, err)
		}
		r.now = noon.Add(time.Minute)
		r.pass(ctx) // between the pick and the adding
		r.holdFrom(r.now, "EXBD.LON")
		r.reply = func(url.Values) string { return c.reply }
		before := len(r.looked())
		for range 3 {
			r.now = r.now.Add(time.Minute)
			r.pass(ctx)
		}
		if got := r.looked()[before:]; !slices.Equal(got, []string{"TIME_SERIES_DAILY EXBD.LON"}) {
			t.Fatalf("%s: after the adding, asked %v", name, got)
		}
		if got := r.shown(); !slices.Equal(got, []string{c.shown}) {
			t.Errorf("%s: shows %q", name, got)
		}
	}
}

func TestTheLoopFindsAHoldingAddedWhileItRuns(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.every = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	wait := func() {
		t.Helper()
		select {
		case <-r.asked:
		case <-time.After(5 * time.Second):
			t.Fatalf("only asked %v", r.made())
		}
	}
	wait() // the stand-in, while nothing is held
	r.holdFrom(noon, "EXBF.AMS")
	wait() // what it is listed in
}

// replies answers each of the three series with its closes, given as day and price in turn.
func replies(daily, weekly, monthly []string) func(url.Values) string {
	return func(q url.Values) string {
		of, field := daily, "Time Series (Daily)"
		switch q.Get("function") {
		case "TIME_SERIES_WEEKLY":
			of, field = weekly, "Weekly Time Series"
		case "TIME_SERIES_MONTHLY":
			of, field = monthly, "Monthly Time Series"
		case "SYMBOL_SEARCH":
			return fmt.Sprintf(`{"bestMatches":[{"1. symbol":%q,"8. currency":"EUR"}]}`, q.Get("keywords"))
		}
		var rows []string
		for i := 0; i < len(of); i += 2 {
			rows = append(rows, fmt.Sprintf(`%q:{"4. close":%q}`, of[i], of[i+1]))
		}
		return fmt.Sprintf(`{%q:{%s}}`, field, strings.Join(rows, ","))
	}
}

var (
	days3  = []string{"2027-02-05", "136", "2027-02-08", "137", "2027-02-09", "138"}
	weeks  = []string{"2026-01-02", "100", "2027-02-05", "136"}
	months = []string{"2025-12-31", "99", "2027-01-29", "130"}
)

// closesOf is each close the holding has, as its day and price.
func (r *rig) closesOf(asset string) []string {
	r.t.Helper()
	all, err := r.db.Closes(context.Background(), model.Person{ID: 1}, asset)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, c := range all {
		out = append(out, fmt.Sprintf("%s %d", c.Day, c.Price/1_000_000))
	}
	return out
}

func (r *rig) hasHistory(asset string) bool {
	r.t.Helper()
	has, err := r.db.HasHistory(context.Background(), model.Person{ID: 1}, asset)
	if err != nil {
		r.t.Fatal(err)
	}
	return has
}

func TestTheRoundsSeriesGoesToEachHoldingOfTheSymbol(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXBF.AMS", "EXBF.AMS")
	r.known("EXBF.AMS")
	r.reply = replies(days3, nil, nil)
	r.pass(context.Background())
	want := []string{"2027-02-05 136", "2027-02-08 137", "2027-02-09 138"}
	for _, asset := range []string{"1", "2"} {
		if got := r.closesOf(asset); !slices.Equal(got, want) {
			t.Errorf("holding %s has %v", asset, got)
		}
	}
	if got := r.row("EXBF.AMS"); got.Price != 138_000_000 || got.Day != "2027-02-09" {
		t.Errorf("the price is %+v", got)
	}
}

func TestAHoldingAddedSinceTheRoundGetsNothingFromIt(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXBF.AMS")
	r.known("EXBF.AMS")
	r.reply = bursting(1)
	r.pass(ctx) // came too soon, so the round asks for it again a minute later
	r.holdFrom(noon.Add(time.Second), "EXBF.AMS")
	asked := 0
	r.reply = func(q url.Values) string {
		if asked++; asked > 1 {
			return "down"
		}
		return replies(days3, nil, nil)(q)
	}
	r.now = noon.Add(time.Minute)
	r.pass(ctx)
	if old, added := r.closesOf("1"), r.closesOf("2"); len(old) != 3 || len(added) != 0 {
		t.Fatalf("the older has %v, the added %v", old, added)
	}
}

func TestARoundNeverPutsAnOlderCloseInPlaceOfANewerPrice(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXBF.AMS")
	r.known("EXBF.AMS")
	r.reply = replies(days3, weeks, months)
	r.pass(ctx)
	r.now = noon.Add(24 * time.Hour)
	r.reply = replies(days3[:4], weeks, months)
	r.pass(ctx)
	if got := r.row("EXBF.AMS"); got.Price != 138_000_000 || got.Day != "2027-02-09" {
		t.Fatalf("the price is %+v", got)
	}
}

// Sam's holding of a fund must not fare differently for Alex holding the same one, or the difference says so.
func TestASourceThatFallsBehindTellsNobodyThatAnotherHoldsTheFund(t *testing.T) {
	t.Parallel()
	const fund = "EXWE.DEX"
	for name, c := range map[string]struct {
		firstLook func(url.Values) string
		want      string
	}{
		"Sam's first look failed":              {down, "2027-02-08 137"},
		"Sam's first look gave an older close": {replies(days3[:2], nil, nil), "2027-02-08 137"},
		"Sam's first look gave a newer one":    {replies(days3, nil, nil), "2027-02-09 138"},
	} {
		sees := func(alexHolds string) (sam, alex string) {
			r := newRig(t).keyed()
			ctx := context.Background()
			r.hold(alexHolds)
			r.reply = replies(days3, weeks, months)
			r.pass(ctx)
			r.holdFrom(noon.Add(time.Minute), fund)
			r.give("2", 2)
			r.reply = c.firstLook
			r.now = noon.Add(2 * time.Minute)
			r.pass(ctx)
			r.reply = replies(days3[:4], weeks, months)
			r.now = noon.Add(24 * time.Hour)
			r.pass(ctx)
			status, err := r.Status(ctx)
			if err != nil {
				t.Fatal(err)
			}
			has, err := r.db.HasHistory(ctx, model.Person{ID: 2}, "2")
			if err != nil {
				t.Fatal(err)
			}
			closes, err := r.db.Closes(ctx, model.Person{ID: 2}, "2")
			if err != nil {
				t.Fatal(err)
			}
			sam = fmt.Sprintf("price %q, closes %v, history %t, last looked up %v", r.shownTo(2), closes, has, *status.LookedUp)
			return sam, fmt.Sprint(r.shownTo(1))
		}
		apart, _ := sees("EXBF.AMS")
		same, alex := sees(fund)
		if same != apart {
			t.Errorf("%s: with the same fund Sam sees %s, with another %s", name, same, apart)
		}
		if !strings.HasPrefix(same, fmt.Sprintf("price [%q]", c.want)) {
			t.Errorf("%s: Sam sees %s", name, same)
		}
		if alex != "[2027-02-09 138]" {
			t.Errorf("%s: Alex sees %s", name, alex)
		}
	}
}

func TestAFirstLooksSeriesGoesToThatHoldingAlone(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.reply = replies(days3, weeks, months)
	r.pass(ctx) // today's round
	r.holdFrom(noon, "EXBF.AMS")
	r.pass(ctx)
	r.holdFrom(noon.Add(time.Minute), "EXBF.AMS")
	r.reply = down
	r.now = noon.Add(2 * time.Minute)
	r.pass(ctx)
	if first, second := r.closesOf("1"), r.closesOf("2"); len(first) != 6 || len(second) != 0 {
		t.Fatalf("the first has %v, the second %v", first, second)
	}
}

func TestHistoryComesAfterThePricesOneHoldingAtATimeWhileThereIsSpare(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	// Two hold the same fund: its price is asked for once, its history for each.
	r.hold("EXA.DEX", "EXA.DEX")
	r.known("EXA.DEX")
	r.reply = replies(days3, weeks, months)
	r.pass(ctx)
	want := []string{
		"TIME_SERIES_DAILY EXA.DEX",
		"TIME_SERIES_WEEKLY EXA.DEX", "TIME_SERIES_MONTHLY EXA.DEX",
		"TIME_SERIES_WEEKLY EXA.DEX", "TIME_SERIES_MONTHLY EXA.DEX",
	}
	if got := r.made(); !slices.Equal(got, want) || !r.hasHistory("1") || !r.hasHistory("2") {
		t.Fatalf("asked %v", got)
	}
}

func TestHistoryWaitsForTheRoundOfTheSameDay(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.reply = replies(days3, weeks, months)
	for _, symbol := range []string{"EXA.DEX", "EXB.DEX", "EXC.DEX", "EXD.DEX", "EXE.DEX", "EXF.DEX"} {
		r.hold(symbol)
		r.known(symbol)
	}
	// Caught up after midnight, so the round at 06:00 takes its calls from the same day's fifteen.
	r.now = time.Date(2027, 2, 11, 1, 0, 0, 0, time.UTC)
	r.pass(context.Background())
	if got := r.made(); len(got) != 6 || len(r.looked()) != 6 {
		t.Fatalf("at night, asked %v", got)
	}
	r.now = time.Date(2027, 2, 11, 6, 0, 0, 0, time.UTC)
	r.pass(context.Background())
	if got := r.made(); len(got) != 15 || len(r.looked()) != 12 {
		t.Fatalf("by the round, asked %v", got)
	}
}

func TestHoldingsAddedInTheEveningGetNoHistoryBeforeTheirRound(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.reply = replies(days3, weeks, months)
	r.pass(ctx)
	r.holdFrom(noon.Add(8*time.Hour), "EXA.DEX", "EXB.DEX", "EXC.DEX", "EXD.DEX", "EXE.DEX")
	if err := r.db.EndLookups(ctx, "2027-02-10"); err != nil {
		t.Fatal(err)
	}
	r.now = time.Date(2027, 2, 11, 0, 1, 0, 0, time.UTC)
	r.pass(ctx)
	r.reply = replies([]string{"2027-02-10", "160"}, weeks, months)
	r.now = time.Date(2027, 2, 11, 6, 0, 0, 0, time.UTC)
	r.pass(ctx)
	want := slices.Repeat([]string{"2027-02-10 160"}, 5)
	if got := r.shown(); !slices.Equal(got, want) {
		t.Fatalf("after the round, shows %q", got)
	}
}

// The daily answer can end before the price another holder's fund already has, which a newer holding may not be given.
func TestAHoldingAddedAfterTheDaysRoundBeganGetsNoEarlyPriceFromAFundAlreadyHeld(t *testing.T) {
	t.Parallel()
	const fund = "EXWE.DEX"
	for _, alexHolds := range []string{fund, "EXBF.AMS"} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.hold(alexHolds)
		r.reply = replies(days3, weeks, months)
		r.pass(ctx) // priced to 9 February
		r.now = noon.Add(24 * time.Hour)
		r.holdFrom(r.now.Add(-time.Minute), fund)
		r.give("2", 2)
		asked := 0
		r.reply = func(q url.Values) string {
			if asked++; asked > 1 {
				return bursting(1)(q)
			}
			return replies(days3[:4], weeks, months)(q)
		}
		r.pass(ctx)
		if got := r.shownTo(2); !slices.Equal(got, []string{""}) {
			t.Errorf("Alex holds %s: Sam sees %q", alexHolds, got)
		}
	}
}

// priced holds symbols that today's round has already priced.
func (r *rig) priced(symbols ...string) {
	r.t.Helper()
	ctx := context.Background()
	if err := r.db.SetPriceKey(ctx, model.PriceKey{Key: testKey, State: model.KeyWorking, Round: roundStart(noon)}); err != nil {
		r.t.Fatal(err)
	}
	for _, symbol := range symbols {
		r.hold(symbol)
		if err := r.db.SavePrice(ctx, model.PriceRow{
			Listing: model.Listing{Symbol: symbol, Currency: "EUR"}, Price: 138_000_000, Day: "2027-02-09",
			AskedAt: noon, AnsweredAt: roundStart(noon),
		}); err != nil {
			r.t.Fatal(err)
		}
	}
}

// Where the clock may stand once a pass begun before midnight makes its calls: just past it, or a day further on
// for a machine that slept.
var woken = []time.Time{
	time.Date(2027, 2, 11, 0, 0, 10, 0, time.UTC),
	time.Date(2027, 2, 12, 0, 1, 0, 0, time.UTC),
}

// overMidnight answers as reply does, and moves the clock from before midnight to woke at the first call.
func (r *rig) overMidnight(woke time.Time, reply func(url.Values) string) {
	r.now = time.Date(2027, 2, 10, 23, 59, 50, 0, time.UTC)
	r.reply = func(q url.Values) string {
		r.now = woke
		return reply(q)
	}
}

func TestFirstLooksThatCrossMidnightLeaveTheNextRoundItsLookups(t *testing.T) {
	t.Parallel()
	for _, woke := range woken {
		r := newRig(t)
		ctx := context.Background()
		var old []string
		for i := range 10 {
			old = append(old, fmt.Sprintf("EX%02d.DEX", i))
		}
		r.priced(old...)
		for i := range 8 {
			r.holdFrom(noon.Add(time.Hour), fmt.Sprintf("EX%02d.DEX", 10+i))
		}
		r.overMidnight(woke, replies(days3, weeks, months))
		r.pass(ctx)
		r.reply = replies([]string{"2027-02-10", "160"}, weeks, months)
		r.now = time.Date(2027, 2, woke.Day(), 6, 0, 0, 0, time.UTC)
		r.pass(ctx)
		want := slices.Repeat([]string{"2027-02-10 160"}, 10)
		if got := r.shown()[:10]; !slices.Equal(got, want) {
			t.Errorf("woken %v: the older holdings show %q", woke, got)
		}
	}
}

func TestHistoryStopsWhenAPassCrossesMidnight(t *testing.T) {
	t.Parallel()
	for _, woke := range woken {
		r := newRig(t)
		r.priced("EXA.DEX", "EXB.DEX")
		r.overMidnight(woke, replies(days3, weeks, months))
		r.pass(context.Background())
		if got := r.made(); len(got) != 1 {
			t.Errorf("woken %v: asked %v", woke, got)
		}
	}
}

func TestASeriesThatFailedIsTheOnlyOneAskedAgainAndNotBeforeTheNextRound(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXBF.AMS")
	r.known("EXBF.AMS")
	ok := replies(days3, weeks, months)
	r.reply = func(q url.Values) string {
		if q.Get("function") == "TIME_SERIES_MONTHLY" {
			return unknown
		}
		return ok(q)
	}
	r.pass(ctx)
	r.pass(ctx)
	if got := r.made(); len(got) != 3 || r.hasHistory("1") {
		t.Fatalf("in the first round, asked %v", got)
	}
	r.reply = ok
	r.now = noon.Add(24 * time.Hour)
	r.pass(ctx)
	if got := r.made()[3:]; !slices.Equal(got, []string{"TIME_SERIES_DAILY EXBF.AMS", "TIME_SERIES_MONTHLY EXBF.AMS"}) || !r.hasHistory("1") {
		t.Fatalf("in the next, asked %v", got)
	}
}

// historyAnswers answers each history call with body, and anything else with a close.
func historyAnswers(body string) func(url.Values) string {
	ok := replies(days3, weeks, months)
	return func(q url.Values) string {
		if f := q.Get("function"); f == "TIME_SERIES_WEEKLY" || f == "TIME_SERIES_MONTHLY" {
			return body
		}
		return ok(q)
	}
}

// history is the calls for price history, the prices left out.
func (r *rig) history() []string {
	return slices.DeleteFunc(r.made(), func(call string) bool { return slices.Contains(r.looked(), call) })
}

func TestASourceThatFailsIsAskedForNoMoreHistoryUntilTheNextRound(t *testing.T) {
	t.Parallel()
	weekly, monthly := "TIME_SERIES_WEEKLY EXA.DEX", "TIME_SERIES_MONTHLY EXA.DEX"
	// The holding's other series is still tried. Too soon is tried once more on a later look, and only once.
	for body, want := range map[string][]string{"down": {weekly, monthly}, `{"Information":"` + burst + `"}`: {weekly, weekly}} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.hold("EXA.DEX", "EXB.DEX")
		r.known("EXA.DEX")
		r.known("EXB.DEX")
		r.reply = historyAnswers(body)
		for range 4 {
			r.pass(ctx)
		}
		if got := r.history(); !slices.Equal(got, want) {
			t.Errorf("%s: asked %v", body, got)
		}
		r.reply = replies(days3, weeks, months)
		r.now = noon.Add(24 * time.Hour)
		r.pass(ctx)
		if !r.hasHistory("1") || !r.hasHistory("2") {
			t.Errorf("%s: in the next round, asked %v", body, r.history())
		}
		// The one that failed waits behind the one not tried.
		if got := r.history()[len(want)]; got != "TIME_SERIES_WEEKLY EXB.DEX" {
			t.Errorf("%s: the next round began with %s", body, got)
		}
	}
}

func TestAWeeklySeriesThatAlwaysFailsDoesNotKeepTheMonthlyOneAway(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXA.DEX", "EXB.DEX")
	r.known("EXA.DEX")
	r.known("EXB.DEX")
	ok := replies(days3, weeks, months)
	r.reply = func(q url.Values) string {
		if q.Get("function") == "TIME_SERIES_WEEKLY" {
			return `{"Weekly Time Series":{}}`
		}
		return ok(q)
	}
	asked := 0
	for day, want := range [][]string{
		{"TIME_SERIES_WEEKLY EXA.DEX", "TIME_SERIES_MONTHLY EXA.DEX"},
		{"TIME_SERIES_WEEKLY EXB.DEX", "TIME_SERIES_MONTHLY EXB.DEX"},
		{"TIME_SERIES_WEEKLY EXA.DEX"},
	} {
		r.now = noon.Add(time.Duration(day) * 24 * time.Hour)
		r.pass(ctx)
		r.pass(ctx)
		got := r.history()[asked:]
		asked += len(got)
		if !slices.Equal(got, want) {
			t.Errorf("day %d: asked %v", day, got)
		}
	}
	if got := r.closesOf("1"); !slices.Contains(got, "2025-12-31 99") {
		t.Errorf("the monthly closes are not kept: %v", got)
	}
}

func TestASecondSeriesThatIsTooSoonAfterAFailedOneIsNotTriedAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX")
	r.known("EXA.DEX")
	r.reply = func(q url.Values) string {
		if q.Get("function") == "TIME_SERIES_MONTHLY" {
			return `{"Information":"` + burst + `"}`
		}
		return historyAnswers("down")(q)
	}
	for range 3 {
		r.pass(context.Background())
	}
	if got := r.history(); len(got) != 2 {
		t.Fatalf("asked %v", got)
	}
}

func TestAHoldingWhoseCallFailedGivesUpItsTurnEvenWithNoCallLeft(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{"empty": `{"Weekly Time Series":{}}`, "unknown": unknown} {
		r := newRig(t).keyed()
		ctx := context.Background()
		r.hold("EXA.DEX", "EXB.DEX")
		r.known("EXA.DEX")
		r.known("EXB.DEX")
		ok := replies(days3, weeks, months)
		r.reply = func(q url.Values) string {
			if q.Get("function") == "TIME_SERIES_WEEKLY" && q.Get("symbol") == "EXA.DEX" {
				return body
			}
			return ok(q)
		}
		for day := range 2 {
			r.now = noon.Add(time.Duration(day) * 24 * time.Hour)
			// The round's two calls and one for history are all that is left.
			for range 12 {
				if _, err := r.db.TakeLookup(ctx, model.DateOf(r.now), true); err != nil {
					t.Fatal(err)
				}
			}
			r.pass(ctx)
		}
		want := []string{"TIME_SERIES_WEEKLY EXA.DEX", "TIME_SERIES_WEEKLY EXB.DEX"}
		if got := r.history(); !slices.Equal(got, want) {
			t.Errorf("%s: asked %v", name, got)
		}
		if !strings.Contains(r.log.String(), "price history was not looked up") {
			t.Errorf("%s: the failure is not logged", name)
		}
	}
}

func TestTheLogDoesNotTellHowManyHoldingsFail(t *testing.T) {
	t.Parallel()
	logged := func(symbols ...string) string {
		r := newRig(t).keyed()
		r.hold(symbols...)
		for _, symbol := range symbols {
			r.known(symbol)
		}
		r.reply = historyAnswers(unknown)
		r.pass(context.Background())
		_, said, _ := strings.Cut(r.log.String(), " level=") // the time left off
		return said
	}
	if one, three := logged("EXA.DEX"), logged("EXA.DEX", "EXB.DEX", "EXC.DEX"); one == "" || one != three {
		t.Fatalf("one failing holding logs %q, three %q", one, three)
	}
}

func TestAHistoryCallCutOffByTheAppStoppingIsNoFailure(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX")
	r.known("EXA.DEX")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ok := replies(days3, weeks, months)
	r.reply = func(q url.Values) string {
		if q.Get("function") == "TIME_SERIES_WEEKLY" {
			cancel()
		}
		return ok(q)
	}
	r.pass(ctx)
	if got := r.log.String(); got != "" {
		t.Fatalf("logged %s", got)
	}
}

func TestHistoryThatIsTooSoonOnceComesOnALaterLook(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXA.DEX")
	r.known("EXA.DEX")
	r.reply = historyAnswers(`{"Information":"` + burst + `"}`)
	r.pass(ctx)
	r.reply = replies(days3, weeks, months)
	r.pass(ctx)
	if !r.hasHistory("1") {
		t.Fatalf("asked %v", r.made())
	}
}

func TestASymbolWithNoHistoryDoesNotHoldUpTheNext(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX", "EXB.DEX")
	r.known("EXA.DEX")
	r.known("EXB.DEX")
	ok := replies(days3, weeks, months)
	r.reply = func(q url.Values) string {
		if q.Get("function") != "TIME_SERIES_DAILY" && q.Get("symbol") == "EXA.DEX" {
			return unknown
		}
		return ok(q)
	}
	r.pass(context.Background())
	if r.hasHistory("1") || !r.hasHistory("2") {
		t.Fatalf("asked %v", r.made())
	}
}

func TestAKeyRefusedForHistoryIsNotAskedAgainThatRound(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX")
	r.known("EXA.DEX")
	r.reply = historyAnswers(refused)
	r.pass(context.Background())
	r.pass(context.Background())
	if got := r.history(); len(got) != 1 {
		t.Fatalf("asked %v", r.made())
	}
}

func TestHistoryWaitsUntilEveryNewHoldingHasHadItsFirstLook(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	r.hold("EXA.DEX")
	r.known("EXA.DEX")
	r.holdFrom(noon, "EXB.DEX")
	ok := replies(days3, weeks, months)
	r.reply = func(q url.Values) string {
		if q.Get("keywords") == "EXB.DEX" {
			return `{"Information":"` + burst + `"}`
		}
		return ok(q)
	}
	r.pass(context.Background())
	if got := r.history(); len(got) != 0 {
		t.Fatalf("asked %v", r.made())
	}
}

func TestDaysMissingBeforeANewSeriesMakeTheHistoryDueAgain(t *testing.T) {
	t.Parallel()
	r := newRig(t).keyed()
	ctx := context.Background()
	r.hold("EXBF.AMS")
	r.known("EXBF.AMS")
	r.reply = replies(days3, weeks, months)
	r.pass(ctx)
	r.now = noon.Add(200 * 24 * time.Hour)
	r.reply = replies([]string{"2027-08-26", "150", "2027-08-27", "151"}, weeks, months)
	r.pass(ctx)
	want := []string{"TIME_SERIES_DAILY EXBF.AMS", "TIME_SERIES_WEEKLY EXBF.AMS", "TIME_SERIES_MONTHLY EXBF.AMS"}
	if got := r.made()[3:]; !slices.Equal(got, want) {
		t.Fatalf("asked %v", got)
	}
}
