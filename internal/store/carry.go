package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// A pending purchase, a hold, often books under a new key, as the bank gives it a new day, amount or text.
// What the hold had, its note, receipt and own category, then goes to the entry it booked as. Every hold that
// leaves the bank's list is parked first, as a claim; the entries new in the read are the targets; and place
// pairs them. What no entry takes stays parked a while, since the bank may drop a hold days before it books
// the purchase. The bank can also list a hold beside the entry it booked as, for days: booked_pairs remembers
// every booked entry that arrived while the hold was listed and could be it. When the hold leaves with no new
// booking, what it has goes to the nearest of those that is its exact twin. The only other one, of its shop or
// alike in amount, may be another purchase: it gets that when the hold's own booking has not come in looseDays.
// After parkedDays a note or receipt still parked is set aside: kept, but matched with nothing any more.
// Entries already stored are never searched for one.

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
			if t.byReference(c.purchase) {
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
		return edge{claim: c, key: t.key}, c.sameAmount(t.purchase) &&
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
func carry(ctx context.Context, tx *sql.Tx, a model.Account, before holds, entries []model.Entry, isNew map[string]bool,
	accounts []model.Account, at time.Time) error {
	account := a.Hash
	// A read of everything also brings what was booked before the holds were made.
	whole := a.CatchUp || a.LastRead.IsZero()
	byKey := make(map[string]model.Entry, len(entries))
	for _, e := range entries {
		byKey[e.Key] = e
	}
	pairs, err := pairsOf(ctx, tx, account, accounts)
	if err != nil {
		return err
	}
	// What was parked before this day is set aside: it takes no part in any matching.
	since := toMicros(at.AddDate(0, 0, -parkedDays))
	// A hold sent again unchanged is still on the page: it keeps its own, and is no target for another's.
	var kept, left []model.Entry
	claimOf := map[string]int64{}
	for _, h := range before.entries {
		if e, ok := byKey[h.Key]; ok && resent(h, e) {
			kept = append(kept, h)
			delete(isNew, h.Key)
			continue
		}
		left = append(left, h)
		if claimOf[h.Key], err = park(ctx, tx, account, h, before, accounts, at); err != nil {
			return err
		}
	}
	var arrived []model.Entry
	var pending, booked []target
	for _, e := range entries {
		t := target{e.Key, purchaseOf(e, accounts)}
		if e.Status != model.StatusBooked {
			pending = append(pending, t)
			if isNew[e.Key] {
				arrived = append(arrived, e)
			}
		} else if isNew[e.Key] {
			booked = append(booked, t)
		}
	}
	next := continued(left, arrived)
	claims, err := claimsOf(ctx, tx, account, since)
	if err != nil {
		return err
	}

	// The claims of holds that go on, and what left for good, in this read or an earlier one.
	var going, waiting []claim
	var gone []leaver
	for _, h := range left {
		c := claim{purchase: purchaseOf(h, accounts)}
		if i := slices.IndexFunc(claims, func(c claim) bool { return c.id == claimOf[h.Key] }); i >= 0 {
			c = claims[i]
			claims = slices.Delete(claims, i, i+1)
		}
		if next[h.Key] == "" {
			gone = append(gone, leaver{hold: h.Key, claim: c})
		} else if c.id != 0 {
			going = append(going, c)
		}
	}
	for _, c := range claims {
		if c.things {
			gone = append(gone, leaver{claim: c})
		} else {
			waiting = append(waiting, c)
		}
	}
	own := newBookings(gone, booked, pairs, whole)
	exact := exactPairs(gone, own, pairs)
	for i, l := range gone {
		if key := exact[i]; key != "" {
			// No other hold may have it now, also where this one has nothing to give.
			for hold, remembered := range pairs {
				pairs[hold] = slices.DeleteFunc(remembered, func(b target) bool { return b.key == key })
			}
			if l.claim.id == 0 {
				continue
			}
			if err := giveStored(ctx, tx, account, l.claim.id, key, before, accounts); err != nil {
				return err
			}
		} else if l.claim.id != 0 {
			waiting = append(waiting, l.claim)
		}
	}

	given := map[int64]bool{}
	hand := func(claims []claim, targets []target) (map[string]bool, error) {
		taken := map[string]bool{}
		for _, p := range place(claims, targets) {
			taken[p.key], given[p.claim] = true, true
			merchant := purchaseOf(byKey[p.key], accounts).merchant
			if err := give(ctx, tx, p.claim, p.key, merchant, before.rememberedFor(byKey[p.key].Flow(), merchant) != 0); err != nil {
				return nil, err
			}
		}
		return taken, nil
	}
	targets := slices.Clone(booked)
	for _, t := range pending {
		if isNew[t.key] {
			targets = append(targets, t)
		}
	}
	early, err := hand(going, targets)
	if err != nil {
		return err
	}
	// A hold that goes on under another key is no target for another's either.
	for _, key := range next {
		early[key] = true
	}
	taken, err := hand(waiting, slices.DeleteFunc(targets, func(t target) bool { return early[t.key] }))
	if err != nil {
		return err
	}
	unsure := map[string]bool{}
	for i, l := range gone {
		if own[i] != "" || exact[i] != "" || given[l.claim.id] {
			continue
		}
		for _, b := range pairs[l.hold] {
			unsure[b.key] = true
		}
		if key := lastResort(l, pairs); key != "" && l.claim.things {
			if _, err := tx.ExecContext(ctx, `UPDATE parked SET booked = (SELECT id FROM entries WHERE account = ?1 AND key = ?2 AND status = ?3)
				WHERE account = ?1 AND id = ?4`, account, key, model.StatusBooked, l.claim.id); err != nil {
				return err
			}
		}
	}
	if err := endWaits(ctx, tx, account, since, before, accounts, at); err != nil {
		return err
	}
	// A claim that only showed its merchant's category is kept no longer than its read: left parked, it would
	// put that category on another shop's purchase of the same amount, and nothing the person set is lost.
	if _, err := tx.ExecContext(ctx, `DELETE FROM parked WHERE account = ? AND NOT has_category AND note IS NULL
		AND NOT EXISTS (SELECT 1 FROM receipts WHERE receipts.parked = parked.id) AND excluded IS NULL AND category IS NOT NULL AND parked_at >= ?`, account, since); err != nil {
		return err
	}

	for i, key := range own {
		// place may have given its things to another one just alike, which leaves this one free.
		if !given[gone[i].claim.id] {
			taken[key] = true
		}
	}
	booked = slices.DeleteFunc(booked, func(t target) bool { return taken[t.key] })
	now := map[string][]target{}
	for _, h := range kept {
		now[h.Key] = pairs[h.Key]
	}
	for old, key := range next {
		now[key] = pairs[old]
	}
	// An entry that is no twin is not trusted once a hold that left may have been it, nor after a read of
	// everything, which may have passed over the hold's own booking.
	for _, h := range pending {
		now[h.key] = slices.DeleteFunc(now[h.key], func(b target) bool { return !h.same(b.purchase) && (whole || unsure[b.key]) })
	}
	moved := twins(slices.DeleteFunc(slices.Clone(pending), func(t target) bool { return countExact(t.purchase, now[t.key]) > 0 }), booked, whole)
	for _, h := range kept {
		key := h.Key
		if to, ok := moved[h.Key]; ok {
			key = to
			for _, table := range []string{"notes", "receipts", "exclusions", "goal_purchases"} {
				if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE `+table+` SET key = ? WHERE account = ? AND key = ?`, to, account, h.Key); err != nil {
					return err
				}
			}
			if err := dropSameFiles(ctx, tx, account, to); err != nil {
				return err
			}
		}
		if category, ok := before.own[h.Key]; ok {
			o := before.origin[h.Key]
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, ?, ?)`,
				account, key, optionalID(category), o.source, o.rule); err != nil {
				return err
			}
		}
	}
	for _, b := range booked {
		for _, h := range pending {
			if couldBook(h.purchase, b.purchase, whole) || !whole && mightBook(h.purchase, b) {
				now[h.key] = append(now[h.key], b)
			}
		}
	}
	return savePairs(ctx, tx, account, now)
}

// endWaits gives what is parked with a booked entry to it once the hold's own has had looseDays to come. What was
// parked before since is set aside: a receipt or a note that no booked purchase came for stays in the database, but
// for good on no purchase, so that it never lands on a later one just like it. A goal it was picked for is free.
func endWaits(ctx context.Context, tx *sql.Tx, account string, since int64, before holds, accounts []model.Account, at time.Time) error {
	last, err := list(ctx, tx, func(scan func(...any) error) (p pair, err error) {
		err = scan(&p.claim, &p.key)
		return p, err
	}, `SELECT p.id, e.key FROM parked AS p JOIN entries AS e ON e.id = p.booked
		WHERE p.account = ?1 AND e.account = ?1 AND e.status = ?2 AND p.parked_at <= ?3`,
		account, model.StatusBooked, toMicros(at.AddDate(0, 0, -looseDays)))
	if err != nil {
		return err
	}
	for _, p := range last {
		if err := giveStored(ctx, tx, account, p.claim, p.key, before, accounts); err != nil {
			return err
		}
	}
	// In every account, as one may never be read again. One still with a booked entry is another account's, whose own
	// next read gives it all it has.
	if _, err := tx.ExecContext(ctx, `UPDATE parked SET goal = NULL, goal_left_out = 0 WHERE parked_at < ? AND booked IS NULL AND goal IS NOT NULL`, since); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM parked WHERE parked_at < ? AND booked IS NULL AND note IS NULL
		AND NOT EXISTS (SELECT 1 FROM receipts WHERE receipts.parked = parked.id)`, since)
	return err
}

// claimsOf leaves out what is set aside.
func claimsOf(ctx context.Context, tx *sql.Tx, account string, since int64) ([]claim, error) {
	return list(ctx, tx, func(scan func(...any) error) (c claim, err error) {
		err = scan(&c.id, &c.reference, &c.merchant, &c.content, &c.credit, &c.currency, &c.amount, &c.day, &c.things, &c.shows)
		return c, err
	}, `SELECT id, reference, merchant, content, credit, currency, amount, day, has_category OR note IS NOT NULL OR EXISTS (SELECT 1 FROM receipts WHERE receipts.parked = parked.id) OR excluded IS NOT NULL,
		category IS NOT NULL FROM parked WHERE account = ? AND parked_at >= ? ORDER BY id`, account, since)
}

// continued gives the new keys of the holds that are still listed under another one, by the old: the count in a
// key moves when a hold alike in day and money comes or goes, and one the bank gives no day has another at every
// read. Unless as many alike leave as arrive, it cannot be told which goes on.
func continued(left, arrived []model.Entry) map[string]string {
	next, used := map[string]string{}, map[string]bool{}
	for _, isIt := range []func(h, e model.Entry) bool{
		func(h, e model.Entry) bool { return h.Reference != "" && h.Reference == e.Reference },
		func(h, e model.Entry) bool {
			return h.BookingDate == e.BookingDate && (h.Reference == "" || e.Reference == "")
		},
		func(h, e model.Entry) bool { return h.Reference == "" && e.Reference == "" && !dated(h) && !dated(e) },
	} {
		for _, h := range left {
			if next[h.Key] != "" || countAlike(h, left) != countAlike(h, arrived) {
				continue
			}
			for _, e := range arrived {
				if !used[e.Key] && samePurchase(h, e) && absDays(h.Day().DaysTo(e.Day())) <= looseDays && isIt(h, e) {
					next[h.Key], used[e.Key] = e.Key, true
					break
				}
			}
		}
	}
	return next
}

// dated says whether the bank gave the entry a day. One without any has the day of the read as its booking date,
// so that date tells only of an entry just read, which still has what the bank sent.
func dated(e model.Entry) bool {
	var sent struct {
		Booking string `json:"booking_date"`
	}
	_ = json.Unmarshal(e.Raw, &sent)
	booking, _ := model.ParseDate(sent.Booking)
	return booking != "" || e.ValueDate != "" || e.TransactionDate != ""
}

func countAlike(h model.Entry, entries []model.Entry) (n int) {
	for _, e := range entries {
		if samePurchase(h, e) {
			n++
		}
	}
	return n
}

// leaver is a hold that left the list for good. hold is its key, empty where it left in an earlier read, and
// the claim has no id where there was nothing to park.
type leaver struct {
	hold  string
	claim claim
}

// fit is a leaver, by its place in the list, and a booked entry it may be.
type fit struct {
	leaver            int
	key               string
	byReference       bool
	things            bool
	remembered, apart int
}

// pick gives each leaver its first entry in the order, and no entry to two.
func pick(fits []fit, order func(a, b fit) int) map[int]string {
	slices.SortStableFunc(fits, order)
	out, used := map[int]string{}, map[string]bool{}
	for _, f := range fits {
		if out[f.leaver] == "" && !used[f.key] {
			out[f.leaver], used[f.key] = f.key, true
		}
	}
	return out
}

// newBookings gives the booked entry new in the read that each leaver is, unless a remembered twin is nearer in
// day. The one with the fewest twins
// remembered comes first: another has those to go to.
func newBookings(gone []leaver, booked []target, pairs map[string][]target, whole bool) map[int]string {
	var fits []fit
	for i, l := range gone {
		for _, b := range booked {
			// Another amount than the hold's is still its own booking where the bank's reference says so.
			byReference := b.byReference(l.claim.purchase)
			nearer := slices.ContainsFunc(pairs[l.hold], func(r target) bool {
				return l.claim.same(r.purchase) && absDays(l.claim.day.DaysTo(r.day)) < absDays(l.claim.day.DaysTo(b.day))
			})
			if byReference || !nearer && couldBook(l.claim.purchase, b.purchase, whole) {
				fits = append(fits, fit{leaver: i, key: b.key, byReference: byReference,
					remembered: countExact(l.claim.purchase, pairs[l.hold]), apart: absDays(l.claim.day.DaysTo(b.day))})
			}
		}
	}
	return pick(fits, func(a, b fit) int {
		return cmp.Or(trueFirst(a.byReference, b.byReference), cmp.Compare(a.remembered, b.remembered), cmp.Compare(a.apart, b.apart))
	})
}

// exactPairs gives the remembered twin that each leaver with no new booking goes to: the nearest in day, and the
// first stored of two as near. With fewer of them than holds, one that has nothing to give comes last.
func exactPairs(gone []leaver, own map[int]string, pairs map[string][]target) map[int]string {
	var fits []fit
	for i, l := range gone {
		for _, b := range pairs[l.hold] {
			if own[i] == "" && l.claim.same(b.purchase) {
				fits = append(fits, fit{leaver: i, key: b.key, things: l.claim.things, apart: absDays(l.claim.day.DaysTo(b.day))})
			}
		}
	}
	return pick(fits, func(a, b fit) int {
		return cmp.Or(trueFirst(a.things, b.things), cmp.Compare(a.apart, b.apart))
	})
}

// lastResort gives the booked entry a leaver goes to if its own never comes: the only one remembered of its shop,
// or, with none of its shop, the only one, where no other hold remembers it too.
func lastResort(l leaver, pairs map[string][]target) string {
	remembered := pairs[l.hold]
	if slices.ContainsFunc(remembered, func(b target) bool { return b.sameShop(l.claim.purchase) }) {
		remembered = slices.DeleteFunc(slices.Clone(remembered), func(b target) bool { return !b.sameShop(l.claim.purchase) })
	}
	if len(remembered) != 1 {
		return ""
	}
	for other, theirs := range pairs {
		if other != l.hold && slices.ContainsFunc(theirs, func(b target) bool { return b.key == remembered[0].key }) {
			return ""
		}
	}
	return remembered[0].key
}

func countExact(hold purchase, booked []target) (n int) {
	for _, b := range booked {
		if hold.same(b.purchase) {
			n++
		}
	}
	return n
}

func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// giveStored gives what is parked under the id to a booked entry already stored.
func giveStored(ctx context.Context, tx *sql.Tx, account string, id int64, key string, before holds, accounts []model.Account) error {
	to, err := scanEntry(tx.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM entries WHERE account = ? AND key = ? AND status = ?`,
		account, key, model.StatusBooked).Scan)
	if err != nil {
		return err
	}
	// A pin only holds an entry as it showed, so what was chosen for the purchase goes over it.
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_categories WHERE account = ?1 AND key = ?2 AND source = 'pin'
		AND EXISTS (SELECT 1 FROM parked WHERE id = ?3 AND has_category AND source <> 'pin')`, account, key, id); err != nil {
		return err
	}
	merchant := purchaseOf(to, accounts).merchant
	return give(ctx, tx, id, key, merchant, before.rememberedFor(to.Flow(), merchant) != 0)
}

// park keeps what a hold that left the bank's list had, and takes its note and receipt off its key, which
// another entry of the read may now have. Its category is the one it showed: its own, else its merchant's.
// The claim it gives is 0 where there was nothing to keep.
func park(ctx context.Context, tx *sql.Tx, account string, h model.Entry, before holds, accounts []model.Account, at time.Time) (int64, error) {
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
	if id := remembered; !hasOwn && id != 0 {
		category = id
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO parked
		(account, reference, merchant, content, credit, currency, amount, day, has_category, category, note, parked_at, excluded, source, rule_id, goal, goal_left_out)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10,
			(SELECT text FROM notes WHERE account = ?1 AND key = ?11), ?12, ?13, ?14, ?15,
			(SELECT goal FROM goal_purchases WHERE account = ?1 AND key = ?11),
			COALESCE((SELECT left_out FROM goal_purchases WHERE account = ?1 AND key = ?11), 0))`,
		account, p.reference, p.merchant, p.content, p.credit, p.currency, p.amount, p.day, hasOwn, category, h.Key, toMicros(at),
		parkedExclusion(excluded, hasExcl), o.source, o.rule)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE receipts SET parked = ?, key = NULL WHERE account = ? AND key = ?`, id, account, h.Key); err != nil {
		return 0, err
	}
	for _, table := range []string{"notes", "exclusions", "goal_purchases"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account = ? AND key = ?`, account, h.Key); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// give hands what was parked to the entry at key, which keeps what it has. A hold that followed its merchant
// keeps that merchant's category when it books under another, unless that one has a category of its own:
// matched by amount alone, it may be another shop's purchase. A note the entry has no room for is set aside.
func give(ctx context.Context, tx *sql.Tx, id int64, key, merchant string, remembered bool) error {
	for _, q := range []string{
		`INSERT OR IGNORE INTO entry_categories (account, key, category, source, rule_id) SELECT account, ?2, category, source, rule_id FROM parked
			WHERE id = ?1 AND (has_category OR merchant <> ?3 AND category IS NOT NULL AND NOT ?4)`,
		`INSERT OR IGNORE INTO exclusions (account, key, excluded) SELECT account, ?2, excluded FROM parked
			WHERE id = ?1 AND excluded IS NOT NULL`,
		`INSERT OR IGNORE INTO goal_purchases (goal, account, key, left_out) SELECT goal, account, ?2, goal_left_out FROM parked
			WHERE id = ?1 AND goal IS NOT NULL`,
		`INSERT OR IGNORE INTO notes (account, key, text) SELECT account, ?2, note FROM parked WHERE id = ?1 AND note IS NOT NULL`,
		`UPDATE receipts SET key = ?2, parked = NULL WHERE parked = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, q, id, key, merchant, remembered); err != nil {
			return err
		}
	}
	var account string
	if err := tx.QueryRowContext(ctx, `UPDATE parked SET parked_at = 0, booked = NULL WHERE id = ? RETURNING account`, id).Scan(&account); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM parked WHERE id = ?1 AND (note IS NULL
		OR note = (SELECT text FROM notes WHERE account = ?2 AND key = ?3))`, id, account, key); err != nil {
		return err
	}
	return dropSameFiles(ctx, tx, account, key)
}

// twins pairs a listed hold with a booked entry new in the read, where each is the other's only one.
func twins(pending, booked []target, whole bool) map[string]string {
	fits := map[string][]string{}
	holdsFit := map[string]int{}
	for _, h := range pending {
		for _, b := range booked {
			if couldBook(h.purchase, b.purchase, whole) {
				fits[h.key] = append(fits[h.key], b.key)
				holdsFit[b.key]++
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

// couldBook says whether a booked entry new in the read may be what the hold booked as, going by all but the
// bank's reference. In a read of everything, one from before the hold is an older purchase just like it.
func couldBook(hold, booked purchase, whole bool) bool {
	return hold.same(booked) && absDays(hold.day.DaysTo(booked.day)) <= looseDays && (!whole || booked.day >= hold.day)
}

// mightBook says whether a booked entry that is no exact twin may still be what the hold booked as: one of its
// shop near in amount, or one of its amount under another name.
func mightBook(hold purchase, booked target) bool {
	_, ok := near(claim{purchase: hold}, booked)
	return ok || hold.sameAmount(booked.purchase) && absDays(hold.day.DaysTo(booked.day)) <= looseDays
}

// pairsOf gives the booked entries remembered for each of the account's holds, the first stored first, by the
// hold's key.
func pairsOf(ctx context.Context, tx *sql.Tx, account string, accounts []model.Account) (map[string][]target, error) {
	type row struct {
		hold string
		model.Entry
	}
	rows, err := list(ctx, tx, func(scan func(...any) error) (r row, err error) {
		r.Entry, err = scanEntry(func(to ...any) error { return scan(append(to, &r.hold)...) })
		return r, err
	}, `SELECT `+entryColumns+`, hold FROM entries JOIN (SELECT entry, key AS hold FROM booked_pairs WHERE account = ?1) ON entry = id
		WHERE account = ?1 AND status = ?2 ORDER BY id`, account, model.StatusBooked)
	out := map[string][]target{}
	for _, r := range rows {
		out[r.hold] = append(out[r.hold], target{r.Key, purchaseOf(r.Entry, accounts)})
	}
	return out, err
}

func savePairs(ctx context.Context, tx *sql.Tx, account string, pairs map[string][]target) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM booked_pairs WHERE account = ?`, account); err != nil {
		return err
	}
	for hold, remembered := range pairs {
		for _, b := range remembered {
			if _, err := tx.ExecContext(ctx, `INSERT INTO booked_pairs (account, key, entry)
				SELECT account, ?, id FROM entries WHERE account = ? AND key = ? AND status = ?`, hold, account, b.key, model.StatusBooked); err != nil {
				return err
			}
		}
	}
	return nil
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
	}, `SELECT key FROM notes WHERE account = ?1 UNION SELECT key FROM receipts WHERE account = ?1 AND key IS NOT NULL`, account)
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

// byReference says that the bank's reference leads from h to the entry. One given to several is not their key,
// which is then made of the reference and more, and it tells nothing of which of them h became.
func (t target) byReference(h purchase) bool {
	return !strings.HasPrefix(t.key, t.reference+"/") && h.sharesReference(t.purchase)
}

// sharesReference goes by days too: the bank gives a reference again in time, as it does to a standing order.
func (p purchase) sharesReference(q purchase) bool {
	return p.reference != "" && p.reference == q.reference && p.credit == q.credit && p.currency == q.currency &&
		absDays(p.day.DaysTo(q.day)) <= looseDays
}

func (p purchase) sameAmount(q purchase) bool {
	return p.credit == q.credit && p.currency == q.currency && p.amount == q.amount
}

func (p purchase) sameShop(q purchase) bool { return p.merchant != "" && p.merchant == q.merchant }
