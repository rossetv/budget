package store

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// A pending purchase, a hold, often books under a new key, as the bank gives it a new day, amount or text.
// What the hold had, its note, receipt and own category, then goes to the entry it booked as. Every hold that
// leaves the bank's list is parked first, as a claim; the entries new in the read are the targets; and place
// pairs them. What no entry takes stays parked a while, since the bank may drop a hold days before it books
// the purchase.

const (
	looseDays  = 7
	looseShare = 30 // percent of the claim's amount
	parkedDays = 14
	// Up to this many claims and targets of one merchant, every way of pairing them is weighed.
	bruteLimit = 6
)

// purchase is what place compares of a hold and of an entry.
type purchase struct {
	reference string
	merchant  string // the merchant's key, empty for none
	content   string
	credit    bool
	currency  string
	amount    model.Cents
	day       model.Date
}

func purchaseOf(e model.Entry, accounts []model.Account) purchase {
	return purchase{
		reference: e.Reference, merchant: model.MerchantKey(model.MerchantOf(e, accounts)), content: content(e),
		credit: e.Credit, currency: e.Currency, amount: e.Amount, day: e.Day(),
	}
}

// claim is a parked hold. One with no things to give takes part only to take its own booking, which keeps
// another claim from taking it: by its reference, and where it showed its merchant's category, which it keeps
// under another merchant's name, by its content, merchant or amount too.
type claim struct {
	id     int64
	things bool // a note, a receipt or a category of its own
	shows  bool // a category, its own or its merchant's
	purchase
}

type target struct {
	key string
	purchase
}

type pair struct {
	claim int64
	key   string
}

// edge is a claim and a target that could be one purchase, and how far apart they are.
type edge struct {
	claim claim
	key   string
	gap   model.Cents
	days  int
}

func compareEdges(a, b edge) int {
	return cmp.Or(cmp.Compare(a.gap, b.gap), cmp.Compare(a.days, b.days), cmp.Compare(a.claim.id, b.claim.id), cmp.Compare(a.key, b.key))
}

// place pairs claims with targets, each at most once. The tiers go from the surest sign to the weakest: the
// bank's reference; the same content; the same merchant, near in amount and day; and the same amount alone.
// The order of either list decides nothing.
func place(claims []claim, targets []target) []pair {
	var pairs []pair
	usedClaim, usedTarget := map[int64]bool{}, map[string]bool{}
	take := func(c claim, key string) {
		pairs = append(pairs, pair{c.id, key})
		usedClaim[c.id], usedTarget[key] = true, true
	}
	// The edges between what is left, of the claims that join in.
	edges := func(joins func(c claim) bool, fits func(c claim, t target) (edge, bool)) []edge {
		var out []edge
		for _, c := range claims {
			if usedClaim[c.id] || !joins(c) {
				continue
			}
			for _, t := range targets {
				if e, ok := fits(c, t); ok && !usedTarget[t.key] {
					out = append(out, e)
				}
			}
		}
		return out
	}
	// A pair only where each is the other's only fit: with more than one either way it cannot be told which.
	unique := func(es []edge) {
		claimFits, targetFits := map[int64]int{}, map[string]int{}
		for _, e := range es {
			claimFits[e.claim.id]++
			targetFits[e.key]++
		}
		for _, e := range es {
			if claimFits[e.claim.id] == 1 && targetFits[e.key] == 1 {
				take(e.claim, e.key)
			}
		}
	}
	greedy := func(es []edge) {
		slices.SortFunc(es, compareEdges)
		for _, e := range es {
			if !usedClaim[e.claim.id] && !usedTarget[e.key] {
				take(e.claim, e.key)
			}
		}
	}

	var byReference []edge
	for _, c := range claims {
		for _, t := range targets {
			// The bank gives a reference again in time, as it does to a standing order.
			if c.reference != "" && c.reference == t.reference && c.credit == t.credit && c.currency == t.currency &&
				absDays(c.day.DaysTo(t.day)) <= looseDays {
				byReference = append(byReference, edge{claim: c, key: t.key})
			}
		}
	}
	unique(byReference)

	givesOrShows := func(c claim) bool { return c.things || c.shows }
	greedy(edges(givesOrShows, func(c claim, t target) (edge, bool) {
		days := absDays(c.day.DaysTo(t.day))
		return edge{claim: c, key: t.key, days: days}, c.same(t.purchase) && days <= looseDays
	}))

	byMerchant := map[string][]edge{}
	for _, e := range edges(givesOrShows, near) {
		byMerchant[e.claim.merchant] = append(byMerchant[e.claim.merchant], e)
	}
	for _, es := range byMerchant {
		if small(es) {
			for _, e := range best(es) {
				take(e.claim, e.key)
			}
			continue
		}
		// A claim that only showed a category never takes a booking from one with things.
		var gives, shows []edge
		for _, e := range es {
			if e.claim.things {
				gives = append(gives, e)
			} else {
				shows = append(shows, e)
			}
		}
		greedy(gives)
		greedy(shows)
	}

	// The bank often rewrites the text when it books, so the merchant differs.
	unique(edges(givesOrShows, func(c claim, t target) (edge, bool) {
		return edge{claim: c, key: t.key}, c.credit == t.credit && c.currency == t.currency && c.amount == t.amount &&
			absDays(c.day.DaysTo(t.day)) <= looseDays
	}))

	slices.SortFunc(pairs, func(a, b pair) int { return cmp.Compare(a.claim, b.claim) })
	return pairs
}

// near says whether a target is of the claim's merchant and close in amount and day, as a booked tip is.
func near(c claim, t target) (edge, bool) {
	gap := max(c.amount-t.amount, t.amount-c.amount)
	days := absDays(c.day.DaysTo(t.day))
	return edge{claim: c, key: t.key, gap: gap, days: days}, c.merchant != "" && c.merchant == t.merchant &&
		c.credit == t.credit && c.currency == t.currency && days <= looseDays && gap*100 <= c.amount*looseShare
}

func small(es []edge) bool {
	claims, targets := map[int64]bool{}, map[string]bool{}
	for _, e := range es {
		claims[e.claim.id], targets[e.key] = true, true
	}
	return len(claims) <= bruteLimit && len(targets) <= bruteLimit
}

// best tries every way of pairing the edges' claims and targets, and keeps the one with the most pairs of claims
// with things, then the most pairs, then with the closest pairs closest: a greedy pick of the closest pair can
// leave a claim without the one it fits.
func best(es []edge) []edge {
	byClaim := map[int64][]edge{}
	var ids []int64
	for _, e := range es {
		if byClaim[e.claim.id] == nil {
			ids = append(ids, e.claim.id)
		}
		byClaim[e.claim.id] = append(byClaim[e.claim.id], e)
	}
	var top, now []edge
	used := map[string]bool{}
	var walk func(i int)
	walk = func(i int) {
		if i == len(ids) {
			if closer(now, top) {
				top = slices.Clone(now)
			}
			return
		}
		walk(i + 1)
		for _, e := range byClaim[ids[i]] {
			if !used[e.key] {
				used[e.key], now = true, append(now, e)
				walk(i + 1)
				used[e.key], now = false, now[:len(now)-1]
			}
		}
	}
	walk(0)
	return top
}

func closer(a, b []edge) bool {
	gives := func(es []edge) (n int) {
		for _, e := range es {
			if e.claim.things {
				n++
			}
		}
		return n
	}
	if ga, gb := gives(a), gives(b); ga != gb {
		return ga > gb
	}
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	a, b = slices.Clone(a), slices.Clone(b)
	slices.SortFunc(a, compareEdges)
	slices.SortFunc(b, compareEdges)
	for i := range a {
		if c := compareEdges(a[i], b[i]); c != 0 {
			return c < 0
		}
	}
	return false
}

// holds is what the account's pending entries had before a read replaces them.
type holds struct {
	entries    []model.Entry
	own        map[string]*int64 // a hold's own category, by key; a nil one is uncategorised
	origin     map[string]origin // where each own category came from, by key
	attached   map[string]bool   // the keys with a note or a receipt
	excluded   map[string]bool   // a person's choice about leaving it out, by key
	remembered map[string]int64  // each merchant's spending category, by its key
	income     map[string]int64  // each payer's income category, by its key
}

// origin is where a purchase's own category came from: source is hand, pin or rule, and rule is the rule's id.
type origin struct {
	source string
	rule   sql.NullInt64
}

// rememberedFor is the category the merchant gives an entry of this flow, 0 for none.
func (h holds) rememberedFor(f model.Flow, merchant string) int64 {
	if f == model.FlowIncome {
		return h.income[merchant]
	}
	return h.remembered[merchant]
}

// holdsOf leaves out what merchants are remembered for where the account does not count: those are the
// shared budget's defaults.
func holdsOf(ctx context.Context, tx *sql.Tx, a model.Account) (h holds, err error) {
	account := a.Hash
	if h.entries, err = list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries WHERE account = ? AND status <> ? ORDER BY id`,
		account, model.StatusBooked); err != nil {
		return h, err
	}
	if h.own, err = accountOverrides(ctx, tx, account); err != nil {
		return h, err
	}
	if h.origin, err = originsOf(ctx, tx, account); err != nil {
		return h, err
	}
	if h.attached, err = attachedKeys(ctx, tx, account); err != nil {
		return h, err
	}
	if h.excluded, err = exclusionsOf(ctx, tx, account); err != nil {
		return h, err
	}
	if !a.Counts {
		return h, nil
	}
	all, err := merchants(ctx, tx)
	if err != nil {
		return h, err
	}
	h.remembered, h.income = map[string]int64{}, map[string]int64{}
	for _, m := range all {
		h.remembered[m.Merchant] = m.CategoryID
		if m.IncomeCategoryID != nil {
			h.income[m.Merchant] = *m.IncomeCategoryID
		}
	}
	return h, nil
}

func originsOf(ctx context.Context, tx *sql.Tx, account string) (map[string]origin, error) {
	type row struct {
		key string
		origin
	}
	rows, err := list(ctx, tx, func(scan func(...any) error) (r row, err error) {
		err = scan(&r.key, &r.source, &r.rule)
		return r, err
	}, `SELECT key, source, rule_id FROM entry_categories WHERE account = ?`, account)
	out := map[string]origin{}
	for _, r := range rows {
		out[r.key] = r.origin
	}
	return out, err
}

// carry gives what the holds had to the entries of the read they became. isNew holds the keys new in the read;
// the pending entries and their own categories are already gone from the tables, and the read's entries saved.
// taken holds the keys of the entries that got what a hold had.
func carry(ctx context.Context, tx *sql.Tx, account string, before holds, entries []model.Entry, isNew map[string]bool,
	accounts []model.Account, at time.Time) (taken map[string]bool, err error) {
	byKey := make(map[string]model.Entry, len(entries))
	for _, e := range entries {
		byKey[e.Key] = e
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM parked WHERE parked_at < ?`, toMicros(at.AddDate(0, 0, -parkedDays))); err != nil {
		return nil, err
	}
	// A hold sent again unchanged is still on the page: it keeps its own, and is no target for another's.
	var kept []model.Entry
	for _, h := range before.entries {
		if e, ok := byKey[h.Key]; ok && resent(h, e) {
			kept = append(kept, h)
			delete(isNew, h.Key)
			continue
		}
		if _, err := park(ctx, tx, account, h, before, accounts, at); err != nil {
			return nil, err
		}
	}
	claims, err := list(ctx, tx, func(scan func(...any) error) (c claim, err error) {
		err = scan(&c.id, &c.reference, &c.merchant, &c.content, &c.credit, &c.currency, &c.amount, &c.day, &c.things, &c.shows)
		return c, err
	}, `SELECT id, reference, merchant, content, credit, currency, amount, day, has_category OR note IS NOT NULL OR image IS NOT NULL OR excluded IS NOT NULL,
		category IS NOT NULL FROM parked WHERE account = ? ORDER BY id`, account)
	if err != nil {
		return nil, err
	}
	var targets []target
	for _, e := range entries {
		if isNew[e.Key] {
			targets = append(targets, target{e.Key, purchaseOf(e, accounts)})
		}
	}
	taken = map[string]bool{}
	for _, p := range place(claims, targets) {
		taken[p.key] = true
		merchant := purchaseOf(byKey[p.key], accounts).merchant
		if err := give(ctx, tx, p.claim, p.key, merchant, before.rememberedFor(byKey[p.key].Flow(), merchant) != 0); err != nil {
			return nil, err
		}
	}
	// A claim that only showed its merchant's category is kept no longer than its read: left parked, it would
	// put that category on another shop's purchase of the same amount, and nothing the person set is lost.
	if _, err := tx.ExecContext(ctx, `DELETE FROM parked WHERE account = ? AND NOT has_category AND note IS NULL AND image IS NULL
		AND excluded IS NULL AND category IS NOT NULL`, account); err != nil {
		return nil, err
	}
	var booked []model.Entry
	for _, e := range entries {
		if isNew[e.Key] && !taken[e.Key] && e.Status == model.StatusBooked {
			booked = append(booked, e)
		}
	}
	moved := twins(kept, booked)
	for _, h := range kept {
		key := h.Key
		if to, ok := moved[h.Key]; ok {
			key, taken[to] = to, true
			for _, table := range []string{"notes", "receipts", "exclusions"} {
				if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE `+table+` SET key = ? WHERE account = ? AND key = ?`, to, account, h.Key); err != nil {
					return nil, err
				}
			}
		}
		if category, ok := before.own[h.Key]; ok {
			o := before.origin[h.Key]
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, ?, ?)`,
				account, key, optionalID(category), o.source, o.rule); err != nil {
				return nil, err
			}
		}
	}
	return taken, nil
}

// carryEdge matches the holds booked just before what was read, of which the read says nothing, with the booked
// entries new in it that no other hold took. A matched hold hands over what it had and goes, so that its
// purchase is not stored twice; the others stay as they are.
func carryEdge(ctx context.Context, tx *sql.Tx, account string, edge []model.Entry, before holds, entries []model.Entry,
	isNew, taken map[string]bool, accounts []model.Account, at time.Time) error {
	byKey := map[string]model.Entry{}
	var targets []target
	for _, e := range entries {
		if isNew[e.Key] && !taken[e.Key] && e.Status == model.StatusBooked {
			byKey[e.Key] = e
			targets = append(targets, target{e.Key, purchaseOf(e, accounts)})
		}
	}
	var claims []claim
	for i, h := range edge {
		_, own := before.own[h.Key]
		_, excluded := before.excluded[h.Key]
		// shows lets one with nothing to give be matched too.
		claims = append(claims, claim{id: int64(i), things: own || excluded || before.attached[h.Key], shows: true, purchase: purchaseOf(h, accounts)})
	}
	for _, p := range place(claims, targets) {
		h := edge[p.claim]
		id, err := park(ctx, tx, account, h, before, accounts, at)
		if err != nil {
			return err
		}
		if id != 0 {
			merchant := purchaseOf(byKey[p.key], accounts).merchant
			if err := give(ctx, tx, id, p.key, merchant, before.rememberedFor(byKey[p.key].Flow(), merchant) != 0); err != nil {
				return err
			}
		}
		for _, table := range []string{"entries", "entry_categories"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account = ? AND key = ?`, account, h.Key); err != nil {
				return err
			}
		}
	}
	return nil
}

// park keeps what a hold that left the bank's list had, and takes its note and receipt off its key, which
// another entry of the read may now have. Its category is the one it showed: its own, else its merchant's.
// The id is 0 where there was nothing to keep.
func park(ctx context.Context, tx *sql.Tx, account string, h model.Entry, before holds, accounts []model.Account, at time.Time) (id int64, err error) {
	own, hasOwn := before.own[h.Key]
	p := purchaseOf(h, accounts)
	excluded, hasExcl := before.excluded[h.Key]
	remembered := before.rememberedFor(h.Flow(), p.merchant)
	if !hasOwn && !hasExcl && !before.attached[h.Key] && h.Reference == "" && remembered == 0 {
		return 0, nil
	}
	category := optionalID(own)
	o := before.origin[h.Key]
	if !hasOwn {
		o = origin{source: "pin"}
	}
	if !hasOwn && remembered != 0 {
		category = remembered
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO parked
		(account, reference, merchant, content, credit, currency, amount, day, has_category, category, note, image, version, parked_at, excluded, source, rule_id)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10,
			(SELECT text FROM notes WHERE account = ?1 AND key = ?11),
			(SELECT image FROM receipts WHERE account = ?1 AND key = ?11),
			(SELECT version FROM receipts WHERE account = ?1 AND key = ?11), ?12, ?13, ?14, ?15) RETURNING id`,
		account, p.reference, p.merchant, p.content, p.credit, p.currency, p.amount, p.day, hasOwn, category, h.Key, toMicros(at),
		parkedExclusion(excluded, hasExcl), o.source, o.rule).Scan(&id); err != nil {
		return 0, err
	}
	for _, table := range []string{"notes", "receipts", "exclusions"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account = ? AND key = ?`, account, h.Key); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// give hands what was parked to the entry at key, which keeps what it has. A hold that followed its merchant
// keeps that merchant's category when it books under another, unless that one has a category of its own:
// matched by amount alone, it may be another shop's purchase.
func give(ctx context.Context, tx *sql.Tx, id int64, key, merchant string, remembered bool) error {
	for _, q := range []string{
		`INSERT OR IGNORE INTO entry_categories (account, key, category, source, rule_id) SELECT account, ?2, category, source, rule_id FROM parked
			WHERE id = ?1 AND (has_category OR merchant <> ?3 AND category IS NOT NULL AND NOT ?4)`,
		`INSERT OR IGNORE INTO exclusions (account, key, excluded) SELECT account, ?2, excluded FROM parked
			WHERE id = ?1 AND excluded IS NOT NULL`,
		`INSERT OR IGNORE INTO notes (account, key, text) SELECT account, ?2, note FROM parked WHERE id = ?1 AND note IS NOT NULL`,
		`INSERT OR IGNORE INTO receipts (account, key, image, version, kind) SELECT account, ?2, image, version, CASE
			WHEN substr(image, 1, 2) = x'ffd8' THEN 'photo' WHEN substr(image, 1, 5) = x'255044462d' THEN 'pdf' ELSE '' END
			FROM parked WHERE id = ?1 AND image IS NOT NULL`,
		`DELETE FROM parked WHERE id = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, q, id, key, merchant, remembered); err != nil {
			return err
		}
	}
	return nil
}

// twins pairs a hold read again with a booked entry new in the read that is its exact twin, where each is the
// other's only one: the bank can list a purchase both ways in a read, and drop the hold in the next, when the
// booked entry is no longer new.
func twins(kept, booked []model.Entry) map[string]string {
	fits := map[string][]string{}
	holdsFit := map[string]int{}
	for _, h := range kept {
		for _, e := range booked {
			if samePurchase(h, e) && absDays(h.Day().DaysTo(e.Day())) <= looseDays {
				fits[h.Key] = append(fits[h.Key], e.Key)
				holdsFit[e.Key]++
			}
		}
	}
	out := map[string]string{}
	for h, keys := range fits {
		if len(keys) == 1 && holdsFit[keys[0]] == 1 {
			out[h] = keys[0]
		}
	}
	return out
}

// parkedExclusion writes a person's choice for the parked table: null for none.
func parkedExclusion(excluded, has bool) any {
	if !has {
		return nil
	}
	return excluded
}

// exclusionsOf reads a person's choices about one account's entries, by key.
func exclusionsOf(ctx context.Context, tx *sql.Tx, account string) (map[string]bool, error) {
	type choice struct {
		key      string
		excluded bool
	}
	rows, err := list(ctx, tx, func(scan func(...any) error) (c choice, err error) {
		err = scan(&c.key, &c.excluded)
		return c, err
	}, `SELECT key, excluded FROM exclusions WHERE account = ?`, account)
	out := map[string]bool{}
	for _, c := range rows {
		out[c.key] = c.excluded
	}
	return out, err
}

// attachedKeys gives the keys of one account that have a note or a receipt.
func attachedKeys(ctx context.Context, tx *sql.Tx, account string) (map[string]bool, error) {
	keys, err := list(ctx, tx, func(scan func(...any) error) (key string, err error) {
		err = scan(&key)
		return key, err
	}, `SELECT key FROM notes WHERE account = ?1 UNION SELECT key FROM receipts WHERE account = ?1`, account)
	out := map[string]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out, err
}

func absDays(n int) int { return max(n, -n) }

// resent says whether e is the pending entry p sent again unchanged.
func resent(p, e model.Entry) bool {
	return p.Key == e.Key && p.BookingDate == e.BookingDate && samePurchase(p, e)
}

func samePurchase(a, b model.Entry) bool {
	return a.Credit == b.Credit && a.Amount == b.Amount && a.Currency == b.Currency && content(a) == content(b)
}

func (p purchase) same(q purchase) bool {
	return p.credit == q.credit && p.amount == q.amount && p.currency == q.currency && p.content == q.content
}
