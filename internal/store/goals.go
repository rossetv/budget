package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

var _ model.GoalStore = (*Store)(nil)

func (s *Store) ReadGoals(ctx context.Context) (l model.Ledger, g model.GoalLedger, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		if l, err = s.unchanged(ctx, tx); err != nil {
			return err
		}
		g, err = goalLedger(ctx, tx)
		return err
	})
	if err != nil {
		return model.Ledger{}, model.GoalLedger{}, err
	}
	return cloneLedger(l), g, nil
}

func (s *Store) ChangeGoals(ctx context.Context, change func(model.Ledger, model.GoalLedger) (model.GoalWrites, error)) (added int64, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		if change == nil {
			return s.settle(ctx, tx)
		}
		rows, err := s.changeGoals(ctx, tx, change)
		added = rows.added
		return err
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// changeGoals saves what is due, what change gives from how things then stand, and what is due after it.
func (s *Store) changeGoals(ctx context.Context, tx *sql.Tx, change func(model.Ledger, model.GoalLedger) (model.GoalWrites, error)) (rows savedRows, err error) {
	now := s.now()
	l, err := s.ledger(ctx, tx)
	if err != nil {
		return rows, err
	}
	if err := s.settleIn(ctx, tx, l, now); err != nil {
		return rows, err
	}
	g, err := goalLedger(ctx, tx)
	if err != nil {
		return rows, err
	}
	g.At = now
	w, err := change(l, g)
	if err != nil {
		return rows, err
	}
	if rows, err = saveGoals(ctx, tx, w); err != nil {
		return rows, err
	}
	// A goal that w brings to its price is paused with it.
	return rows, s.settleIn(ctx, tx, l, now)
}

func (s *Store) SaveGoalOnce(ctx context.Context, ask model.GoalAsk, change func(model.Ledger, model.GoalLedger) (model.GoalWrites, error)) (*model.GoalTry, error) {
	var try *model.GoalTry
	var refused error
	err := s.write(ctx, func(tx *sql.Tx) (err error) {
		var asked string
		if try, asked, err = goalTry(ctx, tx, ask.Person, ask.Token); err != nil {
			return err
		}
		switch {
		case try == nil:
		case try.State == model.TryVoid:
			refused = model.ErrTokenVoid
			return nil
		case asked != ask.Asked:
			refused = model.ErrTokenUsed
			return nil
		default:
			try.Replay = true
			return nil
		}
		// The mark that a refusal leaves goes in with the taking back of what was written before it, so that no
		// other copy of the save comes between them.
		if _, err := tx.ExecContext(ctx, `SAVEPOINT try`); err != nil {
			return err
		}
		var rows savedRows
		if rows, refused = s.changeGoals(ctx, tx, change); refused != nil {
			if _, err := tx.ExecContext(ctx, `ROLLBACK TO try`); err != nil {
				return errors.Join(refused, err)
			}
			rows, ask.Goal, ask.Kind, ask.Asked = savedRows{}, 0, "", ""
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_tokens (person, token, at, kind, asked, goal, move, rate)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, 0), NULLIF(?, 0), NULLIF(?, 0))`,
			ask.Person, ask.Token, toMicros(s.now()), ask.Kind, ask.Asked, cmp.Or(rows.added, ask.Goal), rows.move, rows.rate); err != nil {
			return errors.Join(refused, err)
		}
		try, _, err = goalTry(ctx, tx, ask.Person, ask.Token)
		return err
	})
	if err != nil {
		return nil, err
	}
	return try, refused
}

// voidsKept is how long a void token is remembered, far longer than a request can be on its way.
const voidsKept = 30 * 24 * time.Hour

func (s *Store) SettleGoalToken(ctx context.Context, person int64, token string) (model.GoalTry, error) {
	var try *model.GoalTry
	err := s.write(ctx, func(tx *sql.Tx) (err error) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM goal_tokens WHERE goal IS NULL AND at < ?`, toMicros(s.now().Add(-voidsKept))); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_tokens (person, token, at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
			person, token, toMicros(s.now())); err != nil {
			return err
		}
		try, _, err = goalTry(ctx, tx, person, token)
		return err
	})
	if err != nil {
		return model.GoalTry{}, err
	}
	return *try, nil
}

// goalTry is what a token came to and what was asked with it, nil for one not known. Of the rows it names only the day a
// rate holds from can change, with the budget, so what it stored is told as it was, but for that and the goal's name.
func goalTry(ctx context.Context, tx *sql.Tx, person int64, token string) (*model.GoalTry, string, error) {
	var asked, currency string
	var o model.GoalStored
	err := tx.QueryRowContext(ctx, `SELECT t.asked, t.kind, COALESCE(t.goal, 0), COALESCE(g.name, ''), COALESCE(g.currency, ''),
		COALESCE(abs(m.amount), 0), COALESCE(r.amount, 0), COALESCE(r.every, ''), COALESCE(r.from_day, '')
		FROM goal_tokens t LEFT JOIN goals g ON g.id = t.goal LEFT JOIN goal_moves m ON m.id = t.move LEFT JOIN goal_rates r ON r.id = t.rate
		WHERE t.person = ? AND t.token = ?`, person, token).
		Scan(&asked, &o.Kind, &o.Goal, &o.Name, &currency, &o.Amount, &o.Saving, &o.Every, &o.From)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, "", nil
	case err != nil:
		return nil, "", err
	case o.Goal == 0:
		return &model.GoalTry{Token: token, State: model.TryVoid}, "", nil
	}
	o.Currency = model.CurrencyOf(currency)
	return &model.GoalTry{Token: token, State: model.TryHeld, Stored: &o}, asked, nil
}

// SettleGoalsWith is for the start of the app, before the store is in use. A change a person makes to what
// budgets are cuts periods anew, and those it makes due are closed with nothing saved, unless they begin that
// day: the others have ended or are already running. due is told of one by GoalLedger.Was. A bank read, an approval
// and a zone change save what they make due.
func (s *Store) SettleGoalsWith(due func(time.Time, model.Ledger, model.GoalLedger) model.GoalWrites) {
	s.due = due
}

// settled does what can bring a late transfer or begin a period, saving what goals are due as things stood
// before it and again as they stand after.
func (s *Store) settled(ctx context.Context, do func(*sql.Tx) error) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		// One moment for both, so that no period begins between them.
		now := s.now()
		if err := s.settleAt(ctx, tx, now); err != nil {
			return err
		}
		if err := do(tx); err != nil {
			return err
		}
		return s.settleAt(ctx, tx, now)
	})
}

// recut does a change a person makes to what budgets are. After it only a period beginning that day saves, and what was
// still to come goes by the periods as they now are.
func (s *Store) recut(ctx context.Context, do func(*sql.Tx) error) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		now := s.now()
		if err := s.settleAt(ctx, tx, now); err != nil {
			return err
		}
		var set bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM goal_rates)`).Scan(&set); err != nil {
			return err
		}
		if !set || s.due == nil {
			return do(tx)
		}
		was, err := s.ledger(ctx, tx)
		if err != nil {
			return err
		}
		if err := do(tx); err != nil {
			return err
		}
		return s.settleRecut(ctx, tx, was, now)
	})
}

// settleRecut closes the periods that a changed budget makes due with nothing saved, but for one that begins that day by
// the goals' zone.
func (s *Store) settleRecut(ctx context.Context, tx *sql.Tx, was model.Ledger, now time.Time) error {
	l, err := s.ledger(ctx, tx)
	if err != nil {
		return err
	}
	g, err := goalLedger(ctx, tx)
	if err != nil {
		return err
	}
	g.Was = &was
	w := s.due(now, l, g)
	today := goalsToday(now, g.Zone)
	// The earlier periods close first: today's share depends on what was really saved before it.
	w.Moves, w.Rates = nil, nil
	w.Settled = slices.DeleteFunc(w.Settled, func(p model.SettledPeriod) bool { return p.First == today })
	if _, err := saveGoals(ctx, tx, w); err != nil {
		return err
	}
	return s.settleIn(ctx, tx, l, now)
}

func (s *Store) settle(ctx context.Context, tx *sql.Tx) error {
	return s.settleAt(ctx, tx, s.now())
}

// settleAt loads nothing where nothing can be due, as a bank read and the app's own round ask it every time.
func (s *Store) settleAt(ctx context.Context, tx *sql.Tx, now time.Time) error {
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
	return s.settleIn(ctx, tx, l, now)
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
// price.
func (s *Store) settleIn(ctx context.Context, tx *sql.Tx, l model.Ledger, now time.Time) error {
	if s.due == nil {
		return nil
	}
	g, err := goalLedger(ctx, tx)
	if err != nil {
		return err
	}
	_, err = saveGoals(ctx, tx, s.due(now, l, g))
	return err
}

func goalLedger(ctx context.Context, tx *sql.Tx) (g model.GoalLedger, err error) {
	if g.Zone, err = goalsZone(ctx, tx); err != nil {
		return g, err
	}
	g.Goals, err = list(ctx, tx, func(scan func(...any) error) (o model.Goal, err error) {
		var added int64
		err = scan(&o.ID, &o.Name, &o.Price, &o.Currency, &o.Target, &o.Category, &o.Note, &added, &o.Bought, &o.Removed)
		o.Added = fromMicros(added)
		return o, err
	}, `SELECT id, name, price, currency, target, COALESCE(category, 0), note, added, bought, removed FROM goals ORDER BY id`)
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
		day   model.Date
	}
	links, err := list(ctx, tx, func(scan func(...any) error) (k link, err error) {
		return k, scan(&k.goal, &k.entry.Account, &k.entry.Key, &k.day)
	}, `SELECT p.goal, p.account, p.key, COALESCE(NULLIF(e.transaction_date, ''), e.booking_date, '')
		FROM goal_purchases p LEFT JOIN entries e ON e.account = p.account AND e.key = p.key
		UNION ALL SELECT goal, account, '', day FROM parked WHERE goal IS NOT NULL`)
	if err != nil {
		return g, err
	}
	for _, k := range links {
		// A pending entry's id takes all of it to make.
		if strings.HasPrefix(k.entry.Key, pendingKey) {
			e, err := scanEntry(tx.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM entries WHERE account = ? AND key = ?`, k.entry.Account, k.entry.Key).Scan)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return g, err
			}
			if err == nil {
				k.entry = e
			}
		}
		g := byID[k.goal]
		g.PaidFrom, g.PaidOn = k.entry.Account, k.day
		if k.entry.Key != "" {
			g.Purchase = k.entry.ID()
		}
	}
	g.Moves, err = list(ctx, tx, func(scan func(...any) error) (m model.GoalMove, err error) {
		return m, scan(&m.Goal, &m.Day, &m.Kind, &m.Amount, &m.Person, &m.Name, &m.First, &m.Last)
	}, `SELECT goal, day, kind, amount, COALESCE(person, 0), person_name, first_day, last_day FROM goal_moves ORDER BY day, id`)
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

// savedRows are the ids of what a change saved, 0 for what it did not: the goal it added, and its last move and rate.
type savedRows struct{ added, move, rate int64 }

// saveGoals takes goal 0 in w for the goal that w adds.
func saveGoals(ctx context.Context, tx *sql.Tx, w model.GoalWrites) (rows savedRows, err error) {
	if w.Open != "" {
		if err := openDays(ctx, tx, w.Open); err != nil {
			return rows, err
		}
	}
	if a := w.Add; a != nil {
		if err := tx.QueryRowContext(ctx, `INSERT INTO goals (name, price, currency, target, category, note, added, bought, removed)
			VALUES (?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?, ?) RETURNING id`,
			a.Name, a.Price, a.Currency, a.Target, a.Category, a.Note, toMicros(a.Added), a.Bought, a.Removed).Scan(&rows.added); err != nil {
			return rows, err
		}
		if err := saveOwners(ctx, tx, rows.added, a.Owners); err != nil {
			return rows, err
		}
	}
	of := func(goal int64) int64 {
		if goal == 0 {
			return rows.added
		}
		return goal
	}
	for _, o := range w.Change {
		if err := changeOne(ctx, tx, `UPDATE goals SET name = ?, price = ?, target = ?, category = NULLIF(?, 0), note = ?, bought = ?, removed = ?
			WHERE id = ?`, o.Name, o.Price, o.Target, o.Category, o.Note, o.Bought, o.Removed, o.ID); err != nil {
			return rows, err
		}
		if err := saveOwners(ctx, tx, o.ID, o.Owners); err != nil {
			return rows, err
		}
		// A goal that is shown nowhere must not keep its purchase from another.
		if o.Removed != "" {
			if err := untie(ctx, tx, o.ID); err != nil {
				return rows, err
			}
		}
	}
	for _, m := range w.Moves {
		if err := tx.QueryRowContext(ctx, `INSERT INTO goal_moves (goal, day, kind, amount, person, person_name, first_day, last_day)
			VALUES (?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?) RETURNING id`,
			of(m.Goal), m.Day, m.Kind, m.Amount, m.Person, m.Name, m.First, m.Last).Scan(&rows.move); err != nil {
			return rows, err
		}
	}
	for _, r := range w.Rates {
		if err := tx.QueryRowContext(ctx, `INSERT INTO goal_rates (goal, from_day, amount, resume, every) VALUES (?, ?, ?, ?, ?) RETURNING id`,
			of(r.Goal), r.From, r.Amount, r.Resume, r.Every).Scan(&rows.rate); err != nil {
			return rows, err
		}
	}
	for _, p := range w.Settled {
		if _, err := tx.ExecContext(ctx, `INSERT INTO goal_periods (first_day, last_day) VALUES (?, ?)`, p.First, p.Last); err != nil {
			return rows, err
		}
	}
	if w.Link != nil {
		if err := tie(ctx, tx, of(w.Link.Goal), w.Link.Purchase); err != nil {
			return rows, err
		}
	}
	return rows, nil
}

// openDays does GoalWrites.Open.
func openDays(ctx context.Context, tx *sql.Tx, from model.Date) error {
	const tookNothing = ` AND NOT EXISTS (SELECT 1 FROM goal_moves m WHERE m.kind = 'saved' AND m.first_day = goal_periods.first_day)`
	if _, err := tx.ExecContext(ctx, `UPDATE goal_rates SET from_day = ?1 WHERE from_day > ?1`, from); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM goal_periods WHERE first_day >= ?`+tookNothing, from); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE goal_periods SET last_day = ? WHERE last_day >= ?`+tookNothing, from.AddDays(-1), from)
	return err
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
