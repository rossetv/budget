package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const selectPerson = `SELECT id, admin, name, email, look_back, colour, picture_version, currency, time_zone, COALESCE(last_zone, '') FROM people `

func scanPerson(scan func(...any) error) (p model.Person, err error) {
	err = scan(&p.ID, &p.Admin, &p.Name, &p.Email, &p.LookBack, &p.Colour, &p.Picture, &p.Currency, &p.TimeZone, &p.LastZone)
	return p, missing(err)
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNotFound
	}
	return err
}

func cleanEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func (s *Store) People(ctx context.Context) ([]model.Person, error) {
	rows, err := s.db.QueryContext(ctx, selectPerson+`ORDER BY admin DESC, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var people []model.Person
	for rows.Next() {
		p, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		people = append(people, p)
	}
	return people, rows.Err()
}

func (s *Store) PersonByEmail(ctx context.Context, email string) (model.Person, error) {
	return scanPerson(s.db.QueryRowContext(ctx, selectPerson+`WHERE email = ?`, cleanEmail(email)).Scan)
}

func (s *Store) Claim(ctx context.Context, email string) (p model.Person, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		var claimed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM people WHERE admin = 1)`).Scan(&claimed); err != nil {
			return err
		}
		if claimed {
			return model.ErrClaimed
		}
		p, err = scanPerson(tx.QueryRowContext(ctx, `INSERT INTO people (admin, name, email, look_back, colour)
			VALUES (1, '', ?, ?, 0)
			RETURNING id, admin, name, email, look_back, colour, picture_version, currency, time_zone, COALESCE(last_zone, '')`,
			cleanEmail(email), model.LookBackEverything).Scan)
		return err
	})
	return p, err
}

// AddPerson gives one month of look-back when none is named.
func (s *Store) AddPerson(ctx context.Context, n model.NewPerson) (p model.Person, err error) {
	email, lookBack := cleanEmail(n.Email), n.LookBack
	if lookBack == "" {
		lookBack = model.LookBackMonth
	}
	err = s.write(ctx, func(tx *sql.Tx) error {
		if err := emailFree(ctx, tx, email, 0); err != nil {
			return err
		}
		p, err = scanPerson(tx.QueryRowContext(ctx, `INSERT INTO people (name, email, look_back, colour)
			VALUES (?, ?, ?, (SELECT min(free) FROM (SELECT 1 AS free UNION SELECT colour + 1 FROM people)
				WHERE free NOT IN (SELECT colour FROM people)))
			RETURNING id, admin, name, email, look_back, colour, picture_version, currency, time_zone, COALESCE(last_zone, '')`,
			n.Name, email, lookBack).Scan)
		if err != nil || n.Last4 == "" {
			return err
		}
		return giveWay(ctx, tx, model.Way{Kind: model.WayCard, Last4: n.Last4}, p.ID, p.ID, n.Move)
	})
	return p, err
}

// emailFree gives ErrEmailTaken when somebody other than id has the address.
func emailFree(ctx context.Context, tx *sql.Tx, email string, id int64) error {
	var taken bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM people WHERE email = ? AND id <> ?)`, email, id).Scan(&taken)
	if err == nil && taken {
		return model.ErrEmailTaken
	}
	return err
}

// giveWay makes a way of paying the person's. A card says whose purchases are whose and who sees them, so it
// leaves a member for another only when move says so. On its way to the admin, who holds what nobody else does,
// it may leave the person being changed with no more said.
func giveWay(ctx context.Context, tx *sql.Tx, w model.Way, person, changed int64, move bool) error {
	var admin bool
	if err := tx.QueryRowContext(ctx, `SELECT admin FROM people WHERE id = ?`, person).Scan(&admin); err != nil {
		return missing(err)
	}
	if w.Kind == model.WayCard && !move {
		from := person
		if admin {
			from = changed
		}
		var holder string
		err := tx.QueryRowContext(ctx, `SELECT people.name FROM ways JOIN people ON people.id = ways.person
			WHERE ways.kind = ? AND ways.last4 = ? AND ways.person <> ?`, w.Kind, w.Last4, from).Scan(&holder)
		switch {
		case err == nil:
			return &model.CardTakenError{Holder: holder, Last4: w.Last4}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
	}
	if admin {
		_, err := tx.ExecContext(ctx, `DELETE FROM ways WHERE kind = ? AND last4 = ?`, w.Kind, w.Last4)
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO ways (kind, last4, person) VALUES (?, ?, ?)
		ON CONFLICT (kind, last4) DO UPDATE SET person = excluded.person`, w.Kind, w.Last4, person)
	return err
}

func (s *Store) ChangePerson(ctx context.Context, id int64, c model.PersonChange) error {
	// The admin's time zone is what the day of goals goes by.
	return s.settled(ctx, func(tx *sql.Tx) error {
		p, err := scanPerson(tx.QueryRowContext(ctx, selectPerson+`WHERE id = ?`, id).Scan)
		if err != nil {
			return err
		}
		if c.Name != nil {
			p.Name = *c.Name
		}
		if c.LookBack != nil {
			p.LookBack = *c.LookBack
		}
		if c.Currency != nil {
			p.Currency = *c.Currency
		}
		if c.TimeZone != nil {
			p.TimeZone = *c.TimeZone
		}
		if c.Email != nil {
			email := cleanEmail(*c.Email)
			if p.Admin && email != p.Email {
				return model.ErrAdminFixed
			}
			if err := emailFree(ctx, tx, email, id); err != nil {
				return err
			}
			p.Email = email
		}
		if _, err := tx.ExecContext(ctx, `UPDATE people SET name = ?, email = ?, look_back = ?, currency = ?, time_zone = ? WHERE id = ?`,
			p.Name, p.Email, p.LookBack, p.Currency, p.TimeZone, id); err != nil {
			return err
		}
		for _, w := range c.Pays {
			if err := giveWay(ctx, tx, w.Way, w.Person, id, c.Move); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetAdminEmail is for an admin who has lost their account. It gives ErrNotFound when the site has no
// admin yet and ErrEmailTaken when the address is another person's.
func (s *Store) SetAdminEmail(ctx context.Context, email string) error {
	email = cleanEmail(email)
	return s.write(ctx, func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM people WHERE admin = 1`).Scan(&id); err != nil {
			return missing(err)
		}
		if err := emailFree(ctx, tx, email, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE people SET email = ? WHERE id = ?`, email, id)
		return err
	})
}

func (s *Store) RemovePerson(ctx context.Context, id int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var admin bool
		if err := tx.QueryRowContext(ctx, `SELECT admin FROM people WHERE id = ?`, id).Scan(&admin); err != nil {
			return missing(err)
		}
		if admin {
			return model.ErrAdminFixed
		}
		// Their accounts go back to the admin, who must not find what they wrote on those that are not shared.
		// An account that counts stays as it is.
		for _, table := range []string{"notes", "receipts", "entry_categories", "exclusions", "goal_purchases", "parked", "account_viewers"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account IN (SELECT hash FROM accounts WHERE owner = ? AND counts = 0)`, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET given_name = '', icon = '' WHERE owner = ? AND counts = 0`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE receipts SET added_by = NULL WHERE added_by = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM people WHERE id = ?`, id); err != nil {
			return err
		}
		// A goal always has an owner: one that lost its last is the admin's.
		_, err := tx.ExecContext(ctx, `INSERT INTO goal_owners (goal, person) SELECT goals.id, people.id FROM goals, people
			WHERE people.admin = 1 AND goals.id NOT IN (SELECT goal FROM goal_owners)`)
		return err
	})
}

// Picture gives ErrNotFound for a person without one, too.
func (s *Store) Picture(ctx context.Context, id int64) ([]byte, error) {
	var jpeg []byte
	err := s.db.QueryRowContext(ctx, `SELECT picture FROM people WHERE id = ? AND picture IS NOT NULL`, id).Scan(&jpeg)
	return jpeg, missing(err)
}

func (s *Store) SavePicture(ctx context.Context, id int64, jpeg []byte) error {
	var picture any
	version := ""
	if len(jpeg) > 0 {
		sum := sha256.Sum256(jpeg)
		picture, version = jpeg, hex.EncodeToString(sum[:8])
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		return changeOne(ctx, tx, `UPDATE people SET picture = ?, picture_version = ? WHERE id = ?`, picture, version, id)
	})
}

func (s *Store) Owners(ctx context.Context) (map[model.Way]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, last4, person FROM ways`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	owners := map[model.Way]int64{}
	for rows.Next() {
		var w model.Way
		var person int64
		if err := rows.Scan(&w.Kind, &w.Last4, &person); err != nil {
			return nil, err
		}
		owners[w] = person
	}
	return owners, rows.Err()
}
