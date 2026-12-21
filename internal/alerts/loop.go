package alerts

import (
	"context"
	"log/slog"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// checkEvery is how often the evening alert is looked for, as it falls in a different hour for each zone.
	checkEvery = 10 * time.Minute
	// keepDays is how long the alerts sent once a day are remembered.
	keepDays = 7
	// seeded marks, for a person and a kind sent once for its subject, that what already stood was recorded.
	seeded = "seeded"
)

// Notifier sends the alerts people are due to their devices. It is the only caller of
// Store.HasSentAlert and Store.MarkAlertSent.
type Notifier struct {
	store  model.Store
	views  Views
	sender Sender
	log    *slog.Logger
	now    func() time.Time
	wake   chan struct{}
	pruned model.Date
}

// NewNotifier makes a Notifier that goes by now, as time.Now does.
func NewNotifier(store model.Store, views Views, sender Sender, log *slog.Logger, now func() time.Time) *Notifier {
	return &Notifier{store: store, views: views, sender: sender, log: log, now: now, wake: make(chan struct{}, 1)}
}

// Signal asks for a look at every kind, as a bank was just read. It never waits, and signals that come
// while one is waiting are one.
func (n *Notifier) Signal() {
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// Run looks for alerts at start, at each signal and through the day, until ctx is done.
func (n *Notifier) Run(ctx context.Context) {
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	n.pass(ctx, allKinds)
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.wake:
			n.pass(ctx, allKinds)
		case <-tick.C:
			n.pass(ctx, model.AlertEvening.Bit())
			n.prune(ctx)
		}
	}
}

const allKinds = 1<<5 - 1

func (n *Notifier) prune(ctx context.Context) {
	today := model.DateOf(n.now())
	if today == n.pruned {
		return
	}
	if err := n.store.PruneSentAlerts(ctx, today.AddDays(-keepDays)); err != nil {
		if ctx.Err() == nil {
			n.log.Error("cannot forget old alerts", "err", err)
		}
		return
	}
	n.pruned = today
}

// pass sends what each person with devices is due, of the kinds in only.
func (n *Notifier) pass(ctx context.Context, only int) {
	people, err := n.store.People(ctx)
	if err != nil {
		if ctx.Err() == nil {
			n.log.Error("cannot list people for alerts", "err", err)
		}
		return
	}
	for _, p := range people {
		if ctx.Err() != nil {
			return
		}
		if err := n.person(ctx, p, only); err != nil && ctx.Err() == nil {
			n.log.Error("cannot work out a person's alerts", "person", p.ID, "err", err)
		}
	}
}

func (n *Notifier) person(ctx context.Context, p model.Person, only int) error {
	devices, err := n.store.PushDevices(ctx, p.ID)
	if err != nil || len(devices) == 0 {
		return err
	}
	kinds := 0
	for _, d := range devices {
		kinds |= d.Kinds
	}
	kinds &= only
	if kinds == 0 {
		return nil
	}
	list, worked, err := Candidates(ctx, n.views, p, kinds, n.now())
	if err != nil {
		return err
	}
	var first []model.AlertKind
	for _, k := range []model.AlertKind{model.AlertLateTopUp, model.AlertRegular, model.AlertLimit} {
		// A kind not worked out has no list yet, so what already stands is still to be recorded.
		if kinds&k.Bit() == 0 || worked&k.Bit() == 0 {
			continue
		}
		if done, err := n.store.HasSentAlert(ctx, p.ID, k, seeded, ""); err != nil {
			return err
		} else if done {
			continue
		}
		// Turning alerts on must not send what has long stood, so it is only recorded.
		for i := range list {
			if list[i].Kind == k {
				list[i].Silent = true
			}
		}
		first = append(first, k)
	}
	for _, a := range list {
		sent, err := n.store.HasSentAlert(ctx, p.ID, a.Kind, a.Subject, a.Day)
		if err != nil {
			return err
		}
		if sent {
			continue
		}
		if !a.Silent && !deliver(ctx, n.store, n.sender, n.log, a, devices) {
			continue
		}
		n.mark(ctx, p.ID, a.Kind, a.Subject, a.Day)
	}
	for _, k := range first {
		n.mark(ctx, p.ID, k, seeded, "")
	}
	return nil
}

func (n *Notifier) mark(ctx context.Context, person int64, k model.AlertKind, subject, day string) {
	if err := n.store.MarkAlertSent(ctx, person, k, subject, day); err != nil && ctx.Err() == nil {
		n.log.Error("cannot record an alert as sent", "person", person, "err", err)
	}
}
