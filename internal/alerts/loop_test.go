package alerts

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/push"
	"github.com/rossetv/budget/internal/store"
)

type sentMessage struct {
	endpoint string
	body     string
	opts     push.Options
}

// recorder is a Sender that keeps what it was given and fails as err says.
type recorder struct {
	mu   sync.Mutex
	got  []sentMessage
	err  func(endpoint string) error
	sent chan struct{}
}

func (r *recorder) Send(_ context.Context, sub push.Subscription, payload []byte, opts push.Options) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		if err := r.err(sub.Endpoint); err != nil {
			return err
		}
	}
	r.got = append(r.got, sentMessage{sub.Endpoint, string(payload), opts})
	if r.sent != nil {
		select {
		case r.sent <- struct{}{}:
		default:
		}
	}
	return nil
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.got)
}

type home struct {
	st   *store.Store
	f    *fake
	snd  *recorder
	n    *Notifier
	logs *strings.Builder
	now  time.Time
	p    model.Person
}

func newHome(t *testing.T, kinds int) *home {
	t.Helper()
	ctx := t.Context()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	p, err := st.Claim(ctx, "alex@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SavePushDevice(ctx, model.PushDevice{Person: p.ID, Endpoint: "https://push.example/secret-a", P256dh: "k", Auth: "a", Kinds: kinds}); err != nil {
		t.Fatal(err)
	}
	h := &home{st: st, f: &fake{page: pageAt(wed)}, snd: &recorder{}, logs: &strings.Builder{}, now: wed, p: p}
	h.n = NewNotifier(st, h.f, h.snd, slog.New(slog.NewTextHandler(h.logs, nil)), func() time.Time { return h.now })
	return h
}

// pass runs one look at every kind.
func (h *home) pass(t *testing.T) {
	t.Helper()
	h.n.pass(t.Context(), allKinds)
}

func limitRow(category int64, state model.LimitState) model.LimitRow {
	return model.LimitRow{Category: category, Name: "Eating out", State: state, Every: model.LimitMonth, Left: cents(0)}
}

func TestAlertsTurnedOnSendNothingOfWhatAlreadyStood(t *testing.T) {
	h := newHome(t, mask(model.AlertLimit))
	h.f.lim = model.Limits{Rows: []model.LimitRow{limitRow(3, model.LimitCaution)}}
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatalf("sent %d at first", h.snd.count())
	}
	h.f.lim.Rows = append(h.f.lim.Rows, limitRow(4, model.LimitCaution))
	h.pass(t)
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want the one new subject once", h.snd.count())
	}
	m := h.snd.got[0]
	if m.opts.TTL != longTTL || m.opts.Topic == "" || m.opts.Urgency != push.Normal || !strings.Contains(m.body, `"title"`) {
		t.Errorf("message %+v", m)
	}
}

func TestAlertsLookedAtWhileFiguresAreStaleAreStillSeededWhenFiguresComeBack(t *testing.T) {
	h := newHome(t, mask(model.AlertLimit))
	h.f.lim = model.Limits{Rows: []model.LimitRow{limitRow(3, model.LimitCaution), limitRow(4, model.LimitOver)}}
	read := h.f.page.Updated
	old := wed.Add(-8 * time.Hour)
	h.f.page.Updated = &old
	h.pass(t)
	h.f.page.Updated = read
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatalf("sent %d of what already stood", h.snd.count())
	}
}

func TestALateTopUpAlreadyLateWhileFiguresWereStaleIsSeededNotSent(t *testing.T) {
	h := newHome(t, mask(model.AlertLateTopUp))
	h.f.page.Period.Now.Expected = &model.Expected{Amount: 40000, On: "2027-05-03", Late: true}
	h.now = time.Date(2027, 5, 6, 10, 0, 0, 0, time.UTC)
	h.pass(t) // the banks were last read on Wednesday: too long ago to say
	read := time.Date(2027, 5, 6, 9, 30, 0, 0, time.UTC)
	h.f.page.Updated = &read
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatalf("sent %d of a top-up that was already late", h.snd.count())
	}
}

func TestASilentAlertIsRecordedAndNeverSent(t *testing.T) {
	h := newHome(t, mask(model.AlertLimit))
	h.pass(t) // seeds
	h.f.lim = model.Limits{Rows: []model.LimitRow{limitRow(3, model.LimitOver)}}
	h.pass(t)
	// Over sends the "over" word only; the 80% subject is recorded without a word.
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want 1", h.snd.count())
	}
	for _, a := range candidates(t, h, mask(model.AlertLimit)) {
		sent, err := h.st.HasSentAlert(t.Context(), h.p.ID, a.Kind, a.Subject, a.Day)
		if err != nil || !sent {
			t.Errorf("%s not recorded: %v", a.Subject, err)
		}
	}
}

func candidates(t *testing.T, h *home, kinds int) []Alert {
	t.Helper()
	out, _, err := Candidates(t.Context(), h.f, h.p, kinds, h.now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAFailedSendIsTriedAgainAndAGoneDeviceIsRemoved(t *testing.T) {
	h := newHome(t, mask(model.AlertEvening))
	h.now = time.Date(2027, 5, 5, 21, 30, 0, 0, time.UTC)
	h.f.page.Period.Now.BudgetLeft = 21200
	h.snd.err = func(string) error { return errors.New("dial https://push.example/secret-a: refused") }
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatal("sent despite the error")
	}
	if strings.Contains(h.logs.String(), "secret-a") {
		t.Errorf("the log names the endpoint: %s", h.logs)
	}
	h.snd.err = nil
	h.pass(t)
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want 1 after the retry", h.snd.count())
	}

	h.now = h.now.AddDate(0, 0, 1)
	h.snd.err = func(string) error { return push.ErrGone }
	h.pass(t)
	devices, err := h.st.PushDevices(t.Context(), h.p.ID)
	if err != nil || len(devices) != 0 {
		t.Errorf("devices %v, %v", devices, err)
	}
}

func TestOnlyDevicesThatTakeAKindGetIt(t *testing.T) {
	h := newHome(t, mask(model.AlertOnCourse))
	other := model.PushDevice{Person: h.p.ID, Endpoint: "https://push.example/b", P256dh: "k", Auth: "a", Kinds: mask(model.AlertEvening)}
	if err := h.st.SavePushDevice(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	h.pass(t)
	if h.snd.count() != 1 || h.snd.got[0].endpoint != "https://push.example/secret-a" {
		t.Fatalf("got %+v", h.snd.got)
	}
}

func TestRunSendsAfterASignalAndStopsWhenCancelled(t *testing.T) {
	h := newHome(t, mask(model.AlertOnCourse))
	h.snd.sent = make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { h.n.Run(ctx); close(done) }()
	for range 3 {
		h.n.Signal()
	}
	select {
	case <-h.snd.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("nothing sent")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
	if h.snd.count() != 1 {
		t.Errorf("sent %d, want 1: the day's alert goes once", h.snd.count())
	}
}

func TestPruneKeepsTheOnceRowsOfAWindowStillRunning(t *testing.T) {
	h := newHome(t, mask(model.AlertLimit))
	h.pass(t) // seeds, leaving a row with no day
	h.f.lim = model.Limits{Rows: []model.LimitRow{limitRow(3, model.LimitCaution)}}
	h.pass(t)
	h.now = h.now.AddDate(0, 0, 30)
	h.n.prune(t.Context())
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want 1", h.snd.count())
	}
}

func TestTurningAKindBackOnSendsNothingOfWhatStillStands(t *testing.T) {
	h := newHome(t, mask(model.AlertLimit))
	h.f.lim = model.Limits{Rows: []model.LimitRow{limitRow(3, model.LimitCaution)}}
	h.pass(t) // seeds what stands
	device := model.PushDevice{Person: h.p.ID, Endpoint: "https://push.example/secret-a", P256dh: "k", Auth: "a"}
	device.Kinds = mask(model.AlertEvening)
	if err := h.st.SavePushDevice(t.Context(), device); err != nil {
		t.Fatal(err)
	}
	h.pass(t)
	h.f.lim.Rows = append(h.f.lim.Rows, limitRow(4, model.LimitCaution)) // came up while the kind was off
	device.Kinds = mask(model.AlertLimit)
	if err := h.st.SavePushDevice(t.Context(), device); err != nil {
		t.Fatal(err)
	}
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatalf("sent %d of what already stood when the kind was turned back on", h.snd.count())
	}
}

func TestALateLineInThePlanIsToldOnceWithItsNameAndDayAndNothingElse(t *testing.T) {
	h := newHome(t, mask(model.AlertPlanLate))
	h.f.page = model.PeriodPage{} // a plan needs no shared budget
	h.f.late = []model.LatePlanLine{{Line: "a", Name: "Water", Due: "2027-04-26"}}
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatalf("sent %d of what was late before it was switched on", h.snd.count())
	}
	h.f.late = append(h.f.late, model.LatePlanLine{Line: "b", Name: "Rent", Due: "2027-05-01"})
	h.pass(t)
	h.f.late[1].Name = "Flat"
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want the newly late time once", h.snd.count())
	}
	want := `"title":"Something in your plan is late","body":"Rent was due on Saturday 1 May."`
	if got := h.snd.got[0].body; !strings.Contains(got, want) {
		t.Errorf("sent %s", got)
	}
	h.f.late = []model.LatePlanLine{{Line: "b", Name: "Flat", Due: "2027-06-01"}}
	h.pass(t)
	if h.snd.count() != 2 {
		t.Errorf("sent %d, want the next time it is late told too", h.snd.count())
	}
}

func TestALateLineDueInAMonthNamesTheMonthAndNoDay(t *testing.T) {
	t.Parallel()
	_, body := planLateWords(model.LatePlanLine{Name: "Boiler service", Due: "2027-02-28", InMonth: true})
	if body != "Boiler service was due in February." {
		t.Errorf("got %q", body)
	}
}

func TestALateLineIsToldByTheClockWithNoBankRead(t *testing.T) {
	h := newHome(t, mask(model.AlertPlanLate))
	h.n.tick(t.Context()) // records what stood, which is nothing
	h.f.late = []model.LatePlanLine{{Line: "a", Name: "Rent", Due: "2027-05-01"}}
	h.now = time.Date(2027, 5, 6, 0, 10, 0, 0, time.UTC)
	h.n.tick(t.Context())
	if h.snd.count() != 0 {
		t.Fatal("sent in the night")
	}
	h.now = h.now.Add(10 * time.Hour)
	h.n.tick(t.Context())
	h.pass(t) // a bank read just after
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want the late line once", h.snd.count())
	}
	looks := h.f.lates
	h.now = h.now.Add(10 * time.Minute)
	h.n.tick(t.Context())
	if h.f.lates != looks {
		t.Error("the plan was looked at again within the hour")
	}
}

func TestALateLineFoundAtNightWaitsForTheMorning(t *testing.T) {
	h := newHome(t, mask(model.AlertPlanLate))
	h.now = time.Date(2027, 5, 5, 23, 50, 0, 0, time.UTC)
	h.pass(t) // records what stood, which is nothing
	h.f.late = []model.LatePlanLine{{Line: "a", Name: "Rent", Due: "2027-05-01"}}
	h.now = time.Date(2027, 5, 6, 0, 10, 0, 0, time.UTC)
	h.pass(t) // a bank read, or a start-up
	if h.snd.count() != 0 {
		t.Fatal("sent in the night")
	}
	h.now = time.Date(2027, 5, 6, 9, 0, 0, 0, time.UTC)
	h.n.tick(t.Context())
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want the late line once", h.snd.count())
	}
}

func TestALateLineFoundLateInTheEveningWaitsByThePersonsOwnClock(t *testing.T) {
	t.Parallel()
	h := newHome(t, mask(model.AlertPlanLate))
	zone := "Asia/Tokyo"
	if err := h.st.ChangePerson(t.Context(), h.p.ID, model.PersonChange{TimeZone: &zone}); err != nil {
		t.Fatal(err)
	}
	h.now = time.Date(2027, 5, 5, 3, 0, 0, 0, time.UTC)
	h.pass(t) // records what stood, which is nothing
	h.f.late = []model.LatePlanLine{{Line: "a", Name: "Rent", Due: "2027-05-01"}}
	h.now = time.Date(2027, 5, 5, 13, 0, 0, 0, time.UTC) // 22:00 in Tokyo
	h.pass(t)
	if h.snd.count() != 0 {
		t.Fatal("sent late in the evening")
	}
	h.now = time.Date(2027, 5, 6, 0, 0, 0, 0, time.UTC) // 09:00 in Tokyo
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want the late line once", h.snd.count())
	}
}
