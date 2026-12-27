package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// ownedBy holds for a row of accounts that belongs to the person given as sql.Named("person", id).
const ownedBy = `(accounts.owner = @person
	OR (accounts.owner IS NULL AND EXISTS (SELECT 1 FROM people WHERE id = @person AND admin = 1)))`

// seenBy holds for a row of accounts that the person given as sql.Named("person", id) may see. Every query
// that can reach an account that does not count has it.
const seenBy = `(accounts.counts = 1
	OR ` + ownedBy + `
	OR EXISTS (SELECT 1 FROM account_viewers WHERE account = accounts.hash AND person = @person))`

func (s *Store) SeenAccounts(ctx context.Context, person model.Person) (seen []model.SeenAccount, err error) {
	// One transaction, so that an account given away or unticked meanwhile is not shown as it was before.
	err = s.write(ctx, func(tx *sql.Tx) error {
		seen = nil
		sessions, err := s.sessions()
		if err != nil {
			return err
		}
		all, err := connections(ctx, tx, sessions)
		if err != nil {
			return err
		}
		found, err := accounts(ctx, tx, all, sessions)
		if err != nil {
			return err
		}
		may, err := list(ctx, tx, func(scan func(...any) error) (hash string, err error) {
			err = scan(&hash)
			return hash, err
		}, `SELECT hash FROM accounts WHERE `+seenBy, sql.Named("person", person.ID))
		if err != nil {
			return err
		}
		for _, a := range found {
			if !slices.Contains(may, a.Hash) {
				continue
			}
			one := model.SeenAccount{Account: a, Mine: a.Owner == person.ID}
			if !one.Mine {
				one.Viewers = nil
			}
			if i := slices.IndexFunc(all, func(c model.Connection) bool { return c.ID == a.Connection }); i >= 0 {
				one.Approval = all[i]
			}
			seen = append(seen, one)
		}
		return nil
	})
	return seen, err
}

// The joined columns are renamed so that those of entryColumns stay unambiguous.
const seenEntries = `SELECT ` + entryColumns + `, note, picked, pick, source, rule_id, excluded
	FROM entries
	LEFT JOIN (SELECT account AS note_account, key AS note_key, text AS note FROM notes)
		ON note_account = account AND note_key = key
	LEFT JOIN (SELECT account AS picked, key AS picked_key, category AS pick, source, rule_id FROM entry_categories)
		ON picked = account AND picked_key = key
	LEFT JOIN (SELECT account AS excluded_account, key AS excluded_key, excluded FROM exclusions)
		ON excluded_account = account AND excluded_key = key
	WHERE account IN (SELECT hash FROM accounts WHERE hash IN (SELECT value FROM json_each(@accounts)) AND ` + seenBy + `)
	ORDER BY booking_date, id`

func scanSeenEntry(scan func(...any) error) (e model.SeenEntry, err error) {
	var note, picked, source sql.NullString
	var pick, rule sql.NullInt64
	e.Entry, err = scanEntry(func(columns ...any) error {
		return scan(append(columns, &note, &picked, &pick, &source, &rule, &e.Excluded)...)
	})
	e.Attachment = model.Attachment{Note: note.String}
	if picked.Valid {
		id := pick.Int64 // 0 says uncategorised
		e.Category, e.CategorySource, e.CategoryRule = &id, source.String, rule.Int64
	}
	return e, err
}

func (s *Store) SeenEntries(ctx context.Context, person model.Person, spans []model.AccountSpan) (seen []model.SeenEntry, err error) {
	since := map[string]model.Date{}
	for _, span := range spans {
		// The widest of two spans of one account holds; the empty day sorts first.
		if day, ok := since[span.Account]; !ok || span.Since < day {
			since[span.Account] = span.Since
		}
	}
	wanted, err := json.Marshal(slices.Collect(maps.Keys(since)))
	if err != nil {
		return nil, err
	}
	err = s.write(ctx, func(tx *sql.Tx) error {
		seen, err = list(ctx, tx, scanSeenEntry, seenEntries, sql.Named("accounts", string(wanted)), sql.Named("person", person.ID))
		if err != nil {
			return err
		}
		receipts, err := receiptsOf(ctx, tx)
		if err != nil {
			return err
		}
		for i := range seen {
			seen[i].Receipts = receipts[[2]string{seen[i].Account, seen[i].Key}]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	seen = slices.DeleteFunc(seen, func(e model.SeenEntry) bool { return e.Day() < since[e.Account] })
	slices.SortStableFunc(seen, func(a, b model.SeenEntry) int { return cmp.Compare(a.Day(), b.Day()) })
	return seen, nil
}

func (s *Store) SetViewers(ctx context.Context, person model.Person, account string, people []int64, was ...[]int64) error {
	people = slices.Compact(slices.Sorted(slices.Values(people)))
	return s.write(ctx, func(tx *sql.Tx) error {
		var counts bool
		if err := tx.QueryRowContext(ctx, `SELECT counts FROM accounts WHERE hash = @account AND `+ownedBy,
			sql.Named("account", account), sql.Named("person", person.ID)).Scan(&counts); err != nil {
			return missing(err)
		}
		if counts && len(was) > 0 {
			return model.ErrChanged
		}
		if counts {
			return model.ErrNotFound
		}
		if err := stillTicked(ctx, tx, was, `SELECT person FROM account_viewers WHERE account = ?`, account); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM account_viewers WHERE account = ?`, account); err != nil {
			return err
		}
		for _, viewer := range people {
			// Neither somebody unknown nor the owner gives a row.
			if err := changeOne(ctx, tx, `INSERT INTO account_viewers (account, person)
				SELECT @account, id FROM people WHERE id = @viewer AND id <> @person`,
				sql.Named("account", account), sql.Named("viewer", viewer), sql.Named("person", person.ID)); err != nil {
				return err
			}
		}
		return nil
	})
}

// stillTicked is ErrChanged when was is given and the query finds other people.
func stillTicked(ctx context.Context, tx *sql.Tx, was [][]int64, query string, arg any) error {
	if len(was) == 0 {
		return nil
	}
	now, err := list(ctx, tx, func(scan func(...any) error) (id int64, err error) {
		return id, scan(&id)
	}, query, arg)
	if err != nil {
		return err
	}
	if !samePeople(was[0], now) {
		return model.ErrChanged
	}
	return nil
}

func samePeople(a, b []int64) bool {
	return slices.Equal(slices.Compact(slices.Sorted(slices.Values(a))), slices.Compact(slices.Sorted(slices.Values(b))))
}

func (s *Store) GiveAccount(ctx context.Context, person model.Person, account string, to int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		// One of the two is the admin. Given back to them, the owner is null again, as when the bank was linked.
		if err := changeOne(ctx, tx, `UPDATE accounts SET owner = (SELECT id FROM people WHERE id = @to AND admin = 0)
			WHERE hash = @account AND `+ownedBy+`
			AND EXISTS (SELECT 1 FROM people giver, people taker
				WHERE giver.id = @person AND taker.id = @to AND giver.admin <> taker.admin)`,
			sql.Named("to", to), sql.Named("account", account), sql.Named("person", person.ID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM account_viewers WHERE account = ?`, account)
		return err
	})
}
