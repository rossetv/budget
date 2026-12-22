package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/planner"
)

const (
	maxPlanLines = 200
	maxPlanName  = 60
	// startYears is how far from today a line may start, either way: every due time since is worked out.
	startYears = 10
)

// Plan gives the plan of one person to that person or to someone they ticked.
func (s *Store) Plan(ctx context.Context, person model.Person, of int64, since ...model.Date) (plan model.PersonPlan, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		if person.ID != of {
			var ticked bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM plan_viewers WHERE owner = ? AND person = ?)`, of, person.ID).Scan(&ticked); err != nil {
				return err
			}
			if !ticked {
				return model.ErrNotFound
			}
		}
		plan.Owner = of
		plan.Lines, err = list(ctx, tx, scanPlanLine, `SELECT `+planColumns+` FROM plan_lines WHERE person = ? ORDER BY place`, of)
		if err != nil {
			return err
		}
		plan.Ticks, err = list(ctx, tx, func(scan func(...any) error) (t model.PlanTick, err error) {
			return t, scan(&t.Line, &t.Due, &t.Paid, &t.Amount, &t.Currency, &t.Account, &t.Day)
		}, `SELECT line, due, paid, t.amount, t.currency, t.account, t.day FROM plan_ticks t JOIN plan_lines l ON l.id = line WHERE person = ? AND due >= ? ORDER BY place, due`, of, slices.Max(append(since, "")))
		if err != nil || person.ID != of {
			return err
		}
		plan.Viewers, err = list(ctx, tx, func(scan func(...any) error) (id int64, err error) {
			return id, scan(&id)
		}, `SELECT person FROM plan_viewers WHERE owner = ? ORDER BY person`, of)
		return err
	})
	if err != nil {
		return model.PersonPlan{}, err
	}
	return plan, nil
}

// planColumns are those scanPlanLine reads.
const planColumns = `id, incoming, name, amount, currency, varies, every, COALESCE(weekday, 0), COALESCE(monthday, 0),
	COALESCE(start, ''), section, grp, account, by_hand, words, created`

func scanPlanLine(scan func(...any) error) (l model.PlanLine, err error) {
	var created int64
	err = scan(&l.ID, &l.Incoming, &l.Name, &l.Amount, &l.Currency, &l.Varies, &l.Every, &l.Weekday, &l.Monthday,
		&l.Start, &l.Section, &l.Group, &l.Account, &l.ByHand, &l.Words, &created)
	l.Created = fromMicros(created)
	return l, err
}

// AddPlanLines adds all the lines or none.
func (s *Store) AddPlanLines(ctx context.Context, person model.Person, lines []model.PlanLine) ([]string, error) {
	ids := make([]string, len(lines))
	err := s.write(ctx, func(tx *sql.Tx) error {
		var have, last int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), COALESCE(max(place), 0) FROM plan_lines WHERE person = ?`, person.ID).Scan(&have, &last); err != nil {
			return err
		}
		if have+len(lines) > maxPlanLines {
			return model.ErrPlanFull
		}
		created := toMicros(s.now())
		for i, l := range lines {
			l, err := s.checkPlanLine(ctx, tx, person, l, "", "", "")
			if err != nil {
				return err
			}
			ids[i] = rand.Text()
			if _, err := tx.ExecContext(ctx, `INSERT INTO plan_lines (id, person, incoming, name, amount, currency, varies, every, weekday, monthday,
				start, section, grp, account, by_hand, words, created, place)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0), NULLIF(?, 0), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?)`,
				ids[i], person.ID, l.Incoming, l.Name, l.Amount, l.Currency, l.Varies, l.Every, l.Weekday, l.Monthday,
				l.Start, l.Section, l.Group, l.Account, l.ByHand, l.Words, created, last+1+i); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// ChangePlanLine puts l in place of the maker's line with its ID.
func (s *Store) ChangePlanLine(ctx context.Context, person model.Person, l model.PlanLine) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		held, err := scanPlanLine(tx.QueryRowContext(ctx, `SELECT `+planColumns+` FROM plan_lines WHERE id = ? AND person = ?`, l.ID, person.ID).Scan)
		if err != nil {
			return missing(err)
		}
		if l.KeepAccount {
			l.Account = held.Account
		}
		l, err := s.checkPlanLine(ctx, tx, person, l, held.Account, held.Currency, held.Start)
		if err != nil {
			return err
		}
		// No time due before this day is alerted, so it moves only with what is expected and when.
		since := held.Created
		if l.Incoming != held.Incoming || l.Amount != held.Amount || l.Currency != held.Currency || l.Every != held.Every || l.Weekday != held.Weekday ||
			l.Monthday != held.Monthday || l.Start != held.Start || l.Account != held.Account || l.ByHand != held.ByHand {
			since = s.now()
		}
		_, err = tx.ExecContext(ctx, `UPDATE plan_lines SET incoming = ?, name = ?, amount = ?, currency = ?, varies = ?, every = ?,
			weekday = NULLIF(?, 0), monthday = NULLIF(?, 0), start = NULLIF(?, ''), section = ?, grp = ?, account = ?, by_hand = ?,
			words = COALESCE(NULLIF(?, ''), words), created = ? WHERE id = ?`,
			l.Incoming, l.Name, l.Amount, l.Currency, l.Varies, l.Every,
			l.Weekday, l.Monthday, l.Start, l.Section, l.Group, l.Account, l.ByHand,
			l.Words, toMicros(since), l.ID)
		if err != nil {
			return err
		}
		return moveTicks(ctx, tx, held, l, model.DateOf(s.now().In(model.TimeZone(ctx))))
	})
}

// moveTicks takes the ticks of this month and the one before to the days the line now falls due: each to that of
// its own week, else to the nearest free one of its month. One with no day to go to stays where it is, counting for
// nothing until its day is due again.
func moveTicks(ctx context.Context, tx *sql.Tx, old, l model.PlanLine, today model.Date) error {
	dues := func(l model.PlanLine, month model.Date) []model.Date {
		return planner.Line{Every: l.Every, Weekday: l.Weekday, Monthday: l.Monthday, Start: l.Start}.DueIn(month)
	}
	first, err := time.Parse(time.DateOnly, string(today[:8])+"01")
	if err != nil {
		return err
	}
	for _, month := range []model.Date{model.DateOf(first.AddDate(0, -1, 0)), today} {
		was, now := dues(old, month), dues(l, month)
		if slices.Equal(was, now) {
			continue
		}
		ticked, err := list(ctx, tx, func(scan func(...any) error) (due model.Date, err error) {
			return due, scan(&due)
		}, `SELECT due FROM plan_ticks WHERE line = ? AND substr(due, 1, 7) = ? ORDER BY due`, l.ID, month[:7])
		if err != nil {
			return err
		}
		moves := movedDues(ticked, was, now)
		// Set aside first, so that none lands on one that has yet to move.
		for due := range moves {
			if _, err := tx.ExecContext(ctx, `UPDATE plan_ticks SET due = '~' || due WHERE line = ? AND due = ?`, l.ID, due); err != nil {
				return err
			}
		}
		for due, to := range moves {
			if _, err := tx.ExecContext(ctx, `UPDATE plan_ticks SET due = ? WHERE line = ? AND due = '~' || ?`, to, l.ID, due); err != nil {
				return err
			}
		}
	}
	return nil
}

// movedDues says which of a month's ticked days go to which other day, no two to the same one.
func movedDues(ticked, was, now []model.Date) map[model.Date]model.Date {
	var moving []model.Date
	taken := map[model.Date]bool{}
	for _, due := range ticked {
		if slices.Contains(was, due) {
			moving = append(moving, due)
		} else {
			taken[due] = true
		}
	}
	monday := func(d model.Date) model.Date { return d.AddDays(-(int(d.Weekday()) + 6) % 7) }
	to := map[model.Date]model.Date{}
	// All take the day of their own week before any takes another's.
	for _, due := range moving {
		for _, d := range now {
			if !taken[d] && monday(d) == monday(due) {
				to[due], taken[d] = d, true
				break
			}
		}
	}
	for _, due := range moving {
		if _, placed := to[due]; placed {
			continue
		}
		var nearest model.Date
		for _, d := range now {
			apart := func(d model.Date) int { return max(due.DaysTo(d), d.DaysTo(due)) }
			if !taken[d] && (nearest == "" || apart(d) < apart(nearest)) {
				nearest = d
			}
		}
		if nearest != "" {
			to[due], taken[nearest] = nearest, true
		}
	}
	maps.DeleteFunc(to, func(due, d model.Date) bool { return due == d })
	return to
}

// checkPlanLine gives l as it is to be stored. A line being changed already names held, in heldCurrency, and
// starts on heldStart, which may stay though it has grown old.
func (s *Store) checkPlanLine(ctx context.Context, tx *sql.Tx, person model.Person, l model.PlanLine, held, heldCurrency string, heldStart model.Date) (model.PlanLine, error) {
	if l.Account != "" {
		var currency string
		err := tx.QueryRowContext(ctx, `SELECT currency FROM accounts WHERE hash = @account AND `+seenBy,
			sql.Named("account", l.Account), sql.Named("person", person.ID)).Scan(&currency)
		switch {
		case errors.Is(err, sql.ErrNoRows) && l.Account == held:
			l.Currency = heldCurrency
		case err != nil:
			return l, missing(err)
		// An account that holds several currencies has none to give.
		case currency != "" && currency != "XXX":
			l.Currency = currency
		}
	}
	today := s.now().In(model.TimeZone(ctx))
	earliest, latest := model.DateOf(today.AddDate(-startYears, 0, 0)), model.DateOf(today.AddDate(startYears, 0, 0))
	l.Name, l.Section, l.Group = strings.TrimSpace(l.Name), strings.TrimSpace(l.Section), strings.TrimSpace(l.Group)
	var wrong string
	switch {
	case l.Name == "" || utf8.RuneCountInString(l.Name) > maxPlanName:
		wrong = "a name has 1 to 60 characters"
	case utf8.RuneCountInString(l.Section) > maxPlanName || utf8.RuneCountInString(l.Group) > maxPlanName:
		wrong = "a section or group has at most 60 characters"
	case l.Group != "" && l.Section == "":
		wrong = "a group is within a section"
	case l.Amount <= 0:
		wrong = "an amount is above 0"
	case l.Amount > model.MaxFigure:
		wrong = "the amount is too large"
	case len(l.Currency) != 3 || strings.Trim(l.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "":
		wrong = "a currency is three capital letters"
	case !dueAsItsRhythmNeeds(l):
		wrong = "the days given do not fit how often it is"
	case l.Start != "" && l.Start != heldStart && (l.Start < earliest || l.Start > latest):
		wrong = "a start is within 10 years of today"
	default:
		return l, nil
	}
	return l, fmt.Errorf("%w: %s", model.ErrBadLine, wrong)
}

// dueAsItsRhythmNeeds says whether the line has the fields its rhythm needs and no other.
func dueAsItsRhythmNeeds(l model.PlanLine) bool {
	_, err := model.ParseDate(string(l.Start))
	started := err == nil
	switch l.Every {
	case model.EveryWeek:
		return l.Weekday >= 1 && l.Weekday <= 7 && l.Monthday == 0 && l.Start == ""
	case model.EveryTwoWeeks, model.EveryFourWeeks:
		return l.Weekday == 0 && l.Monthday == 0 && started
	case model.EveryMonth:
		return l.Weekday == 0 && l.Monthday >= 1 && l.Monthday <= 31 && l.Start == ""
	case model.EveryThreeMonths, model.EveryYear, model.EveryOnce:
		return l.Weekday == 0 && l.Monthday == 0 && started && strings.HasSuffix(string(l.Start), "-01")
	}
	return false
}

// RemovePlanLine takes a line and its ticks out of the maker's plan.
func (s *Store) RemovePlanLine(ctx context.Context, person model.Person, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		return changeOne(ctx, tx, `DELETE FROM plan_lines WHERE id = ? AND person = ?`, id, person.ID)
	})
}

// TickPlanLine keeps what the maker said of one due time; a nil paid forgets it.
func (s *Store) TickPlanLine(ctx context.Context, person model.Person, line string, due model.Date, paid *bool, amount *model.Cents, account string, day model.Date) error {
	if _, err := model.ParseDate(string(due)); err != nil {
		return fmt.Errorf("%w: %w", model.ErrBadLine, err)
	}
	if amount != nil && (*amount <= 0 || paid == nil || !*paid) {
		return fmt.Errorf("%w: only a payment has an amount, above 0", model.ErrBadLine)
	}
	if amount != nil && *amount > model.MaxFigure {
		return fmt.Errorf("%w: the amount is too large", model.ErrBadLine)
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var currency string
		if err := tx.QueryRowContext(ctx, `SELECT currency FROM plan_lines WHERE id = ? AND person = ?`, line, person.ID).Scan(&currency); err != nil {
			return missing(err)
		}
		if amount == nil {
			currency = ""
		}
		if err := unlearn(ctx, tx, line, due); err != nil {
			return err
		}
		if paid == nil {
			_, err := tx.ExecContext(ctx, `DELETE FROM plan_ticks WHERE line = ? AND due = ?`, line, due)
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO plan_ticks (line, due, paid, amount, currency, account, day) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (line, due) DO UPDATE SET paid = excluded.paid, amount = excluded.amount, currency = excluded.currency, account = excluded.account, day = excluded.day, was = NULL, taught = NULL`, line, due, *paid, amount, currency, account, day)
		return err
	})
}

// unlearn gives the line back the words it had before the tick of due, unless it has learned others since.
func unlearn(ctx context.Context, tx *sql.Tx, line string, due model.Date) error {
	var was, taught string
	err := tx.QueryRowContext(ctx, `SELECT was, taught FROM plan_ticks WHERE line = ? AND due = ? AND taught IS NOT NULL`, line, due).Scan(&was, &taught)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE plan_lines SET words = ? WHERE id = ? AND words = ?`, was, line, taught); err != nil {
		return err
	}
	// A later tick that took these over must not give them back in its turn.
	_, err = tx.ExecContext(ctx, `UPDATE plan_ticks SET was = ? WHERE line = ? AND was = ?`, was, line, taught)
	return err
}

// LearnWords keeps the bank's words for one of the maker's lines.
func (s *Store) LearnWords(ctx context.Context, person model.Person, line, words string, due ...model.Date) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if len(due) > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE plan_ticks SET was = (SELECT words FROM plan_lines WHERE id = line AND person = ?), taught = ?
				WHERE line = ? AND due = ? AND line IN (SELECT id FROM plan_lines WHERE person = ?)`, person.ID, words, line, due[0], person.ID); err != nil {
				return err
			}
		}
		return changeOne(ctx, tx, `UPDATE plan_lines SET words = ? WHERE id = ? AND person = ?`, words, line, person.ID)
	})
}

// SetPlanViewers ticks these people on the maker's plan and no others.
func (s *Store) SetPlanViewers(ctx context.Context, person model.Person, people []int64, was ...[]int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := stillTicked(ctx, tx, was, `SELECT person FROM plan_viewers WHERE owner = ?`, person.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM plan_viewers WHERE owner = ?`, person.ID); err != nil {
			return err
		}
		people = slices.Compact(slices.Sorted(slices.Values(people)))
		for _, p := range people {
			if p == person.ID {
				return model.ErrNotFound
			}
			if err := changeOne(ctx, tx, `INSERT INTO plan_viewers (owner, person) SELECT ?, id FROM people WHERE id = ?`, person.ID, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// SharedPlans gives whose plans the person is ticked on; an empty plan is not told of.
func (s *Store) SharedPlans(ctx context.Context, person model.Person) (owners []int64, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		owners, err = list(ctx, tx, func(scan func(...any) error) (id int64, err error) {
			return id, scan(&id)
		}, `SELECT owner FROM plan_viewers v WHERE person = ? AND EXISTS (SELECT 1 FROM plan_lines WHERE person = v.owner) ORDER BY owner`, person.ID)
		return err
	})
	return owners, err
}

// PlanOwners gives the people who have a line in a plan.
func (s *Store) PlanOwners(ctx context.Context) (owners []int64, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		owners, err = list(ctx, tx, func(scan func(...any) error) (id int64, err error) {
			return id, scan(&id)
		}, `SELECT DISTINCT person FROM plan_lines ORDER BY person`)
		return err
	})
	return owners, err
}
