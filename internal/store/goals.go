package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

var _ model.GoalStore = (*Store)(nil)

func (s *Store) ReadGoals(ctx context.Context) (l model.Ledger, g model.GoalLedger, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		if l, err = s.ledger(ctx, tx); err != nil {
			return err
		}
		g, err = goalLedger(ctx, tx)
		return err
	})
	return l, g, err
}

func (s *Store) ChangeGoals(ctx context.Context, change func(model.Ledger, model.GoalLedger) (model.GoalWrites, error)) (added int64, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		now := s.now()
		if change == nil {
			return s.settleAt(ctx, tx, now, true)
		}
		l, err := s.ledger(ctx, tx)
		if err != nil {
			return err
		}
		if err := s.settleIn(ctx, tx, l, now, true); err != nil {
			return err
		}
		g, err := goalLedger(ctx, tx)
		if err != nil {
			return err
		}
		g.At = now
		w, err := change(l, g)
		if err != nil {
			return err
		}
		// A token that is here already is a retry of what was saved: nothing of it is saved twice.
		id, done, err := retried(ctx, tx, w)
		if err != nil || done {
			added = id
			return err
		}
		if added, err = saveGoals(ctx, tx, w); err != nil {
			return err
		}
		// A goal that w brings to its price is paused with it.
		return s.settleIn(ctx, tx, l, now, true)
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// SettleGoalsWith is for the start of the app, before the store is in use. A change a person makes to what
// budgets are cuts periods anew, and those it makes due are closed with nothing saved, unless they begin that
// day: the others have ended or are already running. A bank read, an approval and a zone change save what
// they make due.
func (s *Store) SettleGoalsWith(due func(time.Time, model.Ledger, model.GoalLedger) model.GoalWrites) {
	s.due = due
}

// settled does what can bring a late transfer or begin a period, saving what goals are due as things stood
// before it and again as they stand after.
func (s *Store) settled(ctx context.Context, do func(*sql.Tx) error) error {
	return s.around(ctx, do, true)
}

// recut does a change a person makes to what budgets are; after it, only a period beginning that day saves.
func (s *Store) recut(ctx context.Context, do func(*sql.Tx) error) error {
	return s.around(ctx, do, false)
}

func (s *Store) around(ctx context.Context, do func(*sql.Tx) error, saveAfter bool) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		// One moment for both, so that no period begins between them.
		now := s.now()
		if err := s.settleAt(ctx, tx, now, true); err != nil {
			return err
		}
		if err := do(tx); err != nil {
			return err
		}
		return s.settleAt(ctx, tx, now, saveAfter)
	})
}

func (s *Store) settle(ctx context.Context, tx *sql.Tx, save bool) error {
	return s.settleAt(ctx, tx, s.now(), save)
}

// settleAt loads nothing where nothing can be due, as a bank read and the app's own round ask it every time.
func (s *Store) settleAt(ctx context.Context, tx *sql.Tx, now time.Time, save bool) error {
	if s.due == nil {
		return nil
	}
	if due, err := canBeDue(ctx, tx, now); err != nil || !due {
		return err
	}
	l, err := s.ledger(ctx, tx)
	if err != nil {
		return err
	}
	return s.settleIn(ctx, tx, l, now, save)
}

// canBeDue says whether a period not done with yet can take anything: today is past the last one done, and some
// goal has an amount that one of the days after it goes by.
func canBeDue(ctx context.Context, tx *sql.Tx, now time.Time) (due bool, err error) {
	zone, err := goalsZone(ctx, tx)
	if err != nil {
		return false, err
	}
	var from model.Date
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(last_day), '') FROM goal_periods`).Scan(&from); err != nil {
		return false, err
	}
	if from != "" {
		if from >= goalsToday(now, zone) {
			return false, nil
		}
		from = from.AddDays(1)
	}
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM goal_rates r JOIN goals g ON g.id = r.goal
		WHERE r.amount > 0 AND g.bought = '' AND g.removed = '' AND NOT EXISTS (SELECT 1 FROM goal_rates later
			WHERE later.goal = r.goal AND later.id > r.id AND later.from_day <= max(r.from_day, ?)))`, from).Scan(&due)
	return due, err
}

func goalsToday(now time.Time, zone string) model.Date {
	return model.DateOf(now.In(cmp.Or(model.ParseTimeZone(zone), time.UTC)))
}

func goalsZone(ctx context.Context, tx *sql.Tx) (zone string, err error) {
	err = tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT COALESCE(NULLIF(time_zone, ''), last_zone) FROM people WHERE admin = 1), '')`).Scan(&zone)
	return zone, err
}

// settleIn closes the periods due at now, with what goals take from them, and pauses the goals that have their
// price. Without save, only the periods beginning that day by the goals' zone take anything.
func (s *Store) settleIn(ctx context.Context, tx *sql.Tx, l model.Ledger, now time.Time, save bool) error {
	if s.due == nil {
		return nil
	}
	g, err := goalLedger(ctx, tx)
	if err != nil {
		return err
	}
	w := s.due(now, l, g)
	if !save {
		today := goalsToday(now, g.Zone)
		// The earlier periods close first: today's share depends on what was really saved before it.
		w.Moves, w.Rates = nil, nil
		w.Settled = slices.DeleteFunc(w.Settled, func(p model.SettledPeriod) bool { return p.First == today })
		if _, err := saveGoals(ctx, tx, w); err != nil {
			return err
		}
		if g, err = goalLedger(ctx, tx); err != nil {
			return err
		}
		w = s.due(now, l, g)
	}
	_, err = saveGoals(ctx, tx, w)
	return err
}

// retried says whether a token of w is stored already, and gives the goal it added then.
func retried(ctx context.Context, tx *sql.Tx, w model.GoalWrites) (added int64, done bool, err error) {
	if w.Add != nil && w.Add.Token != "" {
		err = tx.QueryRowContext(ctx, `SELECT id FROM goals WHERE token = ?`, w.Add.Token).Scan(&added)
		if !errors.Is(err, sql.ErrNoRows) {
			return added, err == nil, err
		}
	}
	for _, m := range w.Moves {
		if m.Token == "" {
			continue
		}
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM goal_moves WHERE token = ?)`, m.Token).Scan(&done); err != nil || done {
			return 0, done, err
		}
	}
	return 0, false, nil
}

func goalLedger(ctx context.Context, tx *sql.Tx) (g model.GoalLedger, err error) {
	if g.Zone, err = goalsZone(ctx, tx); err != nil {
		return g, err
	}
	g.Goals, err = list(ctx, tx, func(scan func(...any) error) (o model.Goal, err error) {
		var added int64
		err = scan(&o.ID, &o.Name, &o.Price, &o.Currency, &o.Target, &o.Category, &o.Note, &added, &o.Bought, &o.Removed, &o.Token)
		o.Added = fromMicros(added)
		return o, err
	}, `SELECT id, name, price, currency, target, COALESCE(category, 0), note, added, bought, removed, COALESCE(token, '')
		FROM goals ORDER BY id`)
	if err != nil {
		return g, err
	}
	byID := make(map[int64]*model.Goal, len(g.Goals))
	for i := range g.Goals {
		byID[g.Goals[i].ID] = &g.Goals[i]
	}
	type owner struct{ goal, person int64 }
	owners, err := list(ctx, tx, func(scan func(...any) error) (o owner, err error) {
		return o, scan(&o.goal, &o.person)
	}, `SELECT goal, person FROM goal_owners ORDER BY goal, person`)
	if err != nil {
		return g, err
	}
	for _, o := range owners {
		byID[o.goal].Owners = append(byID[o.goal].Owners, o.person)
	}
	type link struct {
		goal  int64
		entry model.Entry
	}
	links, err := list(ctx, tx, func(scan func(...any) error) (k link, err error) {
		return k, scan(&k.goal, &k.entry.Account, &k.entry.Key)
	}, `SELECT goal, account, key FROM goal_purchases`)
	if err != nil {
		return g, err
	}
	for _, k := range links {
		byID[k.goal].Purchase = k.entry.ID()
	}
	g.Moves, err = list(ctx, tx, func(scan func(...any) error) (m model.GoalMove, err error) {
		return m, scan(&m.Goal, &m.Day, &m.Kind, &m.Amount, &m.Person, &m.Name, &m.First, &m.Last, &m.Token)
	}, `SELECT goal, day, kind, amount, COALESCE(person, 0), person_name, first_day, last_day, COALESCE(token, '')
		FROM goal_moves ORDER BY day, id`)
	if err != nil {
		return g, err
	}
	g.Rates, err = list(ctx, tx, func(scan func(...any) error) (r model.GoalRate, err error) {
		return r, scan(&r.Goal, &r.From, &r.Amount, &r.Resume, &r.Every)
	}, `SELECT goal, from_day, amount, resume, every FROM goal_rates ORDER BY id`)
	if err != nil {
		return g, err
	}
	g.Settled, err = list(ctx, tx, func(scan func(...any) error) (p model.SettledPeriod, err error) {
		return p, scan(&p.First, &p.Last)
	}, `SELECT first_day, last_day FROM goal_periods ORDER BY first_day`)
	return g, err
}

// saveGoals gives the id of the goal w adds, which the rest of w means by goal 0.
func saveGoals(ctx context.Context, tx *sql.Tx, w model.GoalWrites) (added int64, err error) {
	if a := w.Add; a != nil {
		if err := tx.QueryRowContext(ctx, `INSERT INTO goals (name, price, currency, target, category, note, added, bought, removed, token)
			VALUES (?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?, ?, NULLIF(?, '')) RETURNING id`,
			a.Name, a.Price, a.Currency, a.Target, a.Category, a.Note, toMicros(a.Added), a.Bought, a.Removed, a.Token).Scan(&added); err != nil {
			return 0, err
		}
		if err := saveOwners(ctx, tx, added, a.Owners); err != nil {
			return 0, err
		}
	}
	of := func(goal int64) int64 {
		if goal == 0 {
			return added
		}
		return goal
	}
	for _, o := range w.Change {
		if err := changeOne(ctx, tx, `UPDATE goals SET name = ?, price = ?, target = ?, category = NULLIF(?, 0), note = ?, bought = ?, removed = ?
			WHERE id = ?`, o.Name, o.Price, o.Target, o.Category, o.Note, o.Bought, o.Removed, o.ID); err != nil {
			return 0, err
		}
		if err := saveOwners(ctx, tx, o.ID, o.Owners); err != nil {
			return 0, err
		}
		// A goal that is shown nowhere must not keep its purchase from another.
		if o.Removed != "" {
			if err := untie(ctx, tx, o.ID); err != nil {
				return 0, err
			}
		}
	}
	for _, m := range w.Moves {
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_moves (goal, day, kind, amount, person, person_name, first_day, last_day, token)
			VALUES (?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?, NULLIF(?, ''))`,
			of(m.Goal), m.Day, m.Kind, m.Amount, m.Person, m.Name, m.First, m.Last, m.Token); err != nil {
			return 0, err
		}
	}
	for _, r := range w.Rates {
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_rates (goal, from_day, amount, resume, every) VALUES (?, ?, ?, ?, ?)`,
			of(r.Goal), r.From, r.Amount, r.Resume, r.Every); err != nil {
			return 0, err
		}
	}
	for _, p := range w.Settled {
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_periods (first_day, last_day) VALUES (?, ?)`, p.First, p.Last); err != nil {
			return 0, err
		}
	}
	if w.Link != nil {
		if err := tie(ctx, tx, of(w.Link.Goal), w.Link.Purchase); err != nil {
			return 0, err
		}
	}
	return added, nil
}

func saveOwners(ctx context.Context, tx *sql.Tx, goal int64, owners []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM goal_owners WHERE goal = ?`, goal); err != nil {
		return err
	}
	for _, person := range owners {
		if err := changeOne(ctx, tx, `INSERT INTO goal_owners (goal, person) SELECT ?, id FROM people WHERE id = ?
			ON CONFLICT (goal, person) DO UPDATE SET person = excluded.person`, goal, person); err != nil {
			return err
		}
	}
	return nil
}

// untie forgets a goal's purchase, also one waiting to be booked again. It stays left out.
func untie(ctx context.Context, tx *sql.Tx, goal int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM goal_purchases WHERE goal = ?`, goal); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE parked SET goal = NULL, goal_left_out = 0 WHERE goal = ?`, goal)
	return err
}

// countAgain counts a goal's purchase again where it was the goal that left it out.
func countAgain(ctx context.Context, tx *sql.Tx, goal int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE exclusions SET excluded = 0
		WHERE (account, key) IN (SELECT account, key FROM goal_purchases WHERE goal = ? AND left_out)`, goal); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE parked SET excluded = 0 WHERE goal = ? AND goal_left_out`, goal)
	return err
}

// tie puts the purchase in the place of the goal's earlier one, which counts again, and leaves it out; "" only
// takes the earlier one off.
func tie(ctx context.Context, tx *sql.Tx, goal int64, purchase string) error {
	if err := countAgain(ctx, tx, goal); err != nil {
		return err
	}
	if err := untie(ctx, tx, goal); err != nil || purchase == "" {
		return err
	}
	e, err := entryByID(ctx, tx, countedEntries, purchase)
	if err != nil {
		return err
	}
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM goal_purchases WHERE account = ? AND key = ?)`, e.Account, e.Key).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return model.ErrPurchaseTaken
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO goal_purchases (goal, account, key, left_out)
		VALUES (?1, ?2, ?3, NOT EXISTS (SELECT 1 FROM exclusions WHERE account = ?2 AND key = ?3 AND excluded))`, goal, e.Account, e.Key); err != nil {
		return err
	}
	_, err = setExcluded(ctx, tx, purchase, true)
	return err
}
