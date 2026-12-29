package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// connections counts one whose session is not here as ended, as after a copy was put back.
func connections(ctx context.Context, tx *sql.Tx, sessions map[int64]session) ([]model.Connection, error) {
	return list(ctx, tx, func(scan func(...any) error) (c model.Connection, err error) {
		var ends, last, next int64
		err = scan(&c.ID, &c.Bank.Country, &c.Bank.Name, &ends, &last, &next, &c.Failures, &c.Ended)
		c.AccessEnds, c.LastTry, c.NextTry = fromMicros(ends), fromMicros(last), fromMicros(next)
		if _, ok := sessions[c.ID]; !ok {
			c.Ended = true
		}
		return c, err
	}, `SELECT id, bank_country, bank_name, access_ends, last_try, next_try, failures, ended FROM connections ORDER BY id`)
}

// reach is one way to an account.
type reach struct {
	connection model.Connection
	account    string
	state      model.AccountState
}

// better puts a connection that still works first, and of those the one that will for longest.
func better(a, b reach) int {
	return cmp.Or(
		worse(a.connection.Ended, b.connection.Ended),
		worse(a.state != model.AccountOpen, b.state != model.AccountOpen),
		b.connection.AccessEnds.Compare(a.connection.AccessEnds),
		cmp.Compare(a.connection.ID, b.connection.ID),
	)
}

func worse(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func accounts(ctx context.Context, tx *sql.Tx, all []model.Connection, sessions map[int64]session) ([]model.Account, error) {
	ways, err := list(ctx, tx, func(scan func(...any) error) (w reach, err error) {
		var id int64
		err = scan(&id, &w.account, &w.state)
		if i := slices.IndexFunc(all, func(c model.Connection) bool { return c.ID == id }); i >= 0 {
			w.connection = all[i]
		}
		return w, err
	}, `SELECT connection, account, state FROM reached`)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(ways, better)
	type viewer struct {
		account string
		person  int64
	}
	viewers, err := list(ctx, tx, func(scan func(...any) error) (v viewer, err error) {
		err = scan(&v.account, &v.person)
		return v, err
	}, `SELECT account, person FROM account_viewers JOIN accounts ON hash = account WHERE counts = 0 ORDER BY person`)
	if err != nil {
		return nil, err
	}
	// One pass over the entries for all accounts: a subquery for each would go through their rows one by one.
	type first struct {
		account string
		day     model.Date
	}
	firsts, err := list(ctx, tx, func(scan func(...any) error) (f first, err error) {
		return f, scan(&f.account, &f.day)
	}, `SELECT account, MIN(booking_date) FROM entries NOT INDEXED WHERE status <> ? GROUP BY account`, model.StatusBooked)
	if err != nil {
		return nil, err
	}
	found, err := list(ctx, tx, func(scan func(...any) error) (a model.Account, err error) {
		var read, balanceRead, shownRead int64
		err = scan(&a.Hash, &a.Holder, &a.Name, &a.Kind, &a.IBAN, &a.OtherID, &a.Currency, &a.Counts, &a.Owner, &a.CatchUp, &a.TracedFrom, &a.Ticks, &read, &balanceRead, &a.Amount, &a.Booked,
			&a.Given, &a.Icon, &a.FullRefused, &shownRead, &a.Shown.Amount, &a.Shown.Booked, &a.OwedSign)
		for _, v := range viewers {
			if v.account == a.Hash {
				a.Viewers = append(a.Viewers, v.person)
			}
		}
		if i := slices.IndexFunc(firsts, func(f first) bool { return f.account == a.Hash }); i >= 0 {
			a.Waiting = firsts[i].day
		}
		a.LastRead, a.BalanceRead, a.ShownRead = fromMicros(read), fromMicros(balanceRead), fromMicros(shownRead)
		if i := slices.IndexFunc(ways, func(w reach) bool { return w.account == a.Hash }); i >= 0 {
			a.Connection, a.State = ways[i].connection.ID, ways[i].state
			if !ways[i].connection.Ended {
				a.UID = sessions[a.Connection].UIDs[a.Hash]
			}
		}
		return a, err
	}, `SELECT hash, holder, name, kind, iban, other_id, currency, counts,
		COALESCE(owner, (SELECT id FROM people WHERE admin = 1), 0), catch_up,
		COALESCE(traced_from, ''),
		ticks, last_read, balance_read, balance, booked,
		given_name, icon, full_refused, shown_read, shown_balance, shown_booked, owed_sign / 2 FROM accounts ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(found, func(a, b model.Account) int { return cmp.Compare(a.Connection, b.Connection) })
	return found, nil
}

func (s *Store) SaveApproval(ctx context.Context, connection int64, bank model.BankID, approved model.Session) (int64, error) {
	id := connection
	err := s.settled(ctx, func(tx *sql.Tx) error {
		ends := toMicros(approved.ValidUntil)
		if id == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO connections (bank_country, bank_name, access_ends) VALUES (?, ?, ?) RETURNING id`,
				bank.Country, bank.Name, ends).Scan(&id); err != nil {
				return err
			}
		} else if err := changeOne(ctx, tx, `UPDATE connections SET access_ends = ?, failures = 0, ended = 0 WHERE id = ?`, ends, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE reached SET state = ? WHERE connection = ?`, model.AccountNotApproved, id); err != nil {
			return err
		}
		this := session{ID: approved.ID, UIDs: map[string]string{}}
		for _, a := range approved.Accounts {
			this.UIDs[a.Hash] = a.UID
			if err := saveAccount(ctx, tx, id, a); err != nil {
				return err
			}
		}
		// The file comes before the commit: if the app stops between the two, the bank only has to be
		// approved again.
		return s.changeSessions(ctx, tx, func(all map[int64]session) { all[id] = this })
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func saveAccount(ctx context.Context, tx *sql.Tx, connection int64, a model.Account) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (hash) DO UPDATE SET holder = excluded.holder, name = excluded.name, kind = excluded.kind,
			iban = excluded.iban, other_id = excluded.other_id, currency = excluded.currency,
			full_refused = 0`,
		a.Hash, a.Holder, a.Name, a.Kind, a.IBAN, a.OtherID, a.Currency); err != nil {
		return err
	}
	return saveState(ctx, tx, connection, a.Hash, a.State)
}

func saveState(ctx context.Context, tx *sql.Tx, connection int64, account string, state model.AccountState) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO reached (connection, account, state) VALUES (?, ?, ?)
		ON CONFLICT (connection, account) DO UPDATE SET state = excluded.state`, connection, account, state)
	return err
}

// changeSessions also drops the sessions of connections that are gone.
func (s *Store) changeSessions(ctx context.Context, tx *sql.Tx, change func(map[int64]session)) error {
	all, err := s.sessions()
	if err != nil {
		return err
	}
	change(all)
	known, err := connections(ctx, tx, all)
	if err != nil {
		return err
	}
	for id := range all {
		if !slices.ContainsFunc(known, func(c model.Connection) bool { return c.ID == id }) {
			delete(all, id)
		}
	}
	return s.saveSessions(all)
}

func (s *Store) SaveTry(ctx context.Context, connection int64, t model.Try) error {
	return s.write(ctx, func(tx *sql.Tx) error { return saveTry(ctx, tx, connection, t) })
}

func saveTry(ctx context.Context, tx *sql.Tx, connection int64, t model.Try) error {
	return changeOne(ctx, tx, `UPDATE connections SET last_try = ?, next_try = ?, failures = ?, ended = ? WHERE id = ?`,
		toMicros(t.LastTry), toMicros(t.NextTry), t.Failures, t.Ended, connection)
}

func (s *Store) Count(ctx context.Context, choice model.CountChoice, keep func(model.Ledger) model.Kept) error {
	ticked := choice.Accounts
	return s.recut(ctx, func(tx *sql.Tx) error {
		l, err := s.ledger(ctx, tx)
		if err != nil {
			return err
		}
		people, err := personIDs(ctx, tx)
		if err != nil {
			return err
		}
		var admin int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT id FROM people WHERE admin = 1), 0)`).Scan(&admin); err != nil {
			return err
		}
		for _, a := range l.Accounts {
			now := a.Viewers
			if a.Counts {
				now = slices.DeleteFunc(slices.Clone(people), func(id int64) bool { return id == a.Owner })
			}
			if was, ok := choice.Was[a.Hash]; ok && (was.Counts != a.Counts || !samePeople(was.People, now)) {
				return model.ErrChanged
			}
		}
		if err := canCount(l.Accounts, people, admin, choice); err != nil {
			return err
		}
		if err := saveKept(ctx, tx, keep(l)); err != nil {
			return err
		}
		for _, a := range l.Accounts {
			counts := slices.Contains(ticked, a.Hash)
			if counts == a.Counts {
				continue
			}
			// The balance is as old as the last read that looked at it, and the history may have a gap. One stopped
			// before any read since it was counted gave its rows no turn, so what it noted before stays.
			if err := changeOne(ctx, tx, `UPDATE accounts SET counts = ?1, ticks = ticks + 1, last_read = 0, balance_read = 0, balance = 0, booked = 0,
				shown_read = 0, shown_balance = 0, shown_booked = 0,
				stopped = CASE WHEN NOT ?1 AND last_read <> 0
					THEN (SELECT COALESCE(MAX(id), 0) FROM entries WHERE account = accounts.hash AND status = ?2) ELSE stopped END
				WHERE hash = ?3`, counts, model.StatusBooked, a.Hash); err != nil {
				return err
			}
			if err := replaceViewers(ctx, tx, a, people, choice); err != nil {
				return err
			}
		}
		return nil
	})
}

func personIDs(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	return list(ctx, tx, func(scan func(...any) error) (id int64, err error) {
		err = scan(&id)
		return id, err
	}, `SELECT id FROM people ORDER BY id`)
}

// replaceViewers follows a change of the tick of a: everyone sees one that counts, so it has no viewers.
func replaceViewers(ctx context.Context, tx *sql.Tx, a model.Account, people []int64, choice model.CountChoice) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM account_viewers WHERE account = ?`, a.Hash); err != nil {
		return err
	}
	if !a.Counts {
		return nil
	}
	viewers := choice.Viewers[a.Hash]
	if choice.KeepEveryone {
		viewers = people
	}
	for _, id := range people {
		if id != a.Owner && slices.Contains(viewers, id) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO account_viewers (account, person) VALUES (?, ?)`, a.Hash, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// everyoneSees says whether nobody would learn anything new if a counted.
func everyoneSees(a model.Account, people []int64) bool {
	return !slices.ContainsFunc(people, func(id int64) bool { return id != a.Owner && !slices.Contains(a.Viewers, id) })
}

func canCount(all []model.Account, people []int64, admin int64, choice model.CountChoice) error {
	ticked := choice.Accounts
	if len(ticked) == 0 {
		return model.ErrNoneCounts
	}
	currency := ""
	for _, hash := range ticked {
		i := slices.IndexFunc(all, func(a model.Account) bool { return a.Hash == hash })
		if i < 0 {
			return model.ErrNotFound
		}
		a := all[i]
		// An account no one else was given is the admin's, and their yes is what shares it. This is asked first, so
		// that nothing is said of the state of an account the admin may not see.
		confirmed := a.Owner == admin && slices.Contains(choice.Confirmed, hash)
		if !a.Counts && !confirmed && !everyoneSees(a, people) {
			return model.ErrNotShared
		}
		// One that counts already may stay, so that its purchases need not leave the page.
		if !a.Counts && (a.State != model.AccountOpen || a.Currency == "") {
			return model.ErrUnusable
		}
		if currency != "" && a.Currency != currency {
			return model.ErrCurrencies
		}
		currency = a.Currency
	}
	return nil
}

// leaving picks the accounts that go with connection ?1: those no other approval, ?2 aside, reaches.
const leaving = `FROM accounts WHERE hash IN (SELECT account FROM reached WHERE connection = ?1)
	AND NOT EXISTS (SELECT 1 FROM reached WHERE account = hash AND connection <> ?1 AND state <> ?2)`

// Leaving gives the accounts that disconnecting would delete.
func (s *Store) Leaving(ctx context.Context, connection int64) (hashes []string, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		hashes, err = list(ctx, tx, func(scan func(...any) error) (h string, err error) {
			return h, scan(&h)
		}, `SELECT hash `+leaving, connection, model.AccountNotApproved)
		return err
	})
	return hashes, err
}

func (s *Store) Disconnect(ctx context.Context, connection int64, keep func(model.Ledger) model.Kept) error {
	return s.recut(ctx, func(tx *sql.Tx) error {
		l, err := s.ledger(ctx, tx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(l.Connections, func(c model.Connection) bool { return c.ID == connection }) {
			return model.ErrNotFound
		}
		if err := saveKept(ctx, tx, keep(l)); err != nil {
			return err
		}
		// What hangs on the accounts goes with them.
		if _, err := tx.ExecContext(ctx, `DELETE `+leaving, connection, model.AccountNotApproved); err != nil {
			return err
		}
		if err := changeOne(ctx, tx, `DELETE FROM connections WHERE id = ?`, connection); err != nil {
			return err
		}
		return s.changeSessions(ctx, tx, func(all map[int64]session) { delete(all, connection) })
	})
}
