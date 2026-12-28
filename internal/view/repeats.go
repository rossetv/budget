package view

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/planner"
	"github.com/rossetv/budget/internal/rules"
)

// maxRepeatName is the longest name a line of a plan takes.
const maxRepeatName = 60

// Repeats lists the running regular payments of the accounts the person may see, each account and direction by
// itself, less those a line of their plan covers. A move between two accounts of one person is no money in.
func (v *View) Repeats(ctx context.Context, p model.Person) ([]model.Repeat, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return nil, err
	}
	accounts, err := v.seen(ctx, s)
	if err != nil {
		return nil, err
	}
	entries, err := v.entries(ctx, s, s.me, spans(accounts))
	if err != nil {
		return nil, err
	}
	plan, err := v.feedOf(ctx, s, s.me.ID)
	if err != nil {
		return nil, err
	}
	today := s.money.rules.Today()
	parts := map[string]int{} // by Purchase.ID, the line that takes the payment as part of its amount
	for i, times := range plan.plan.Match(today.AddDays(-92), today.AddDays(31)) {
		for _, t := range times {
			for _, part := range t.Parts {
				parts[plan.ids[plan.plan.Lines[i].Account+"\x00"+part.ID]] = i
			}
		}
	}

	// Only the accounts seen are known here, so that no other number changes what a payment is called.
	var known []model.Account
	owner := map[string]int64{}
	for _, a := range accounts {
		known = append(known, a.Account)
		owner[a.Hash] = a.Owner
	}
	names := s.toldApart(known, s.short)
	own := movesOfOnesOwn(entries, known, owner)
	found := map[string]model.Repeat{} // what the payments of one key share
	var payments []rules.Purchase
	for _, e := range entries {
		merchant := model.MerchantOf(e.Entry, known)
		words := model.MerchantKey(merchant)
		if e.Status != model.StatusBooked || e.Amount <= 0 || words == "" {
			continue
		}
		if custom := s.merchants[words].Custom; custom != "" {
			merchant = custom
		}
		key := strings.Join([]string{e.Account, e.Currency, words}, "\x00")
		if e.Credit {
			key += "\x00in"
		}
		found[key] = model.Repeat{Incoming: e.Credit, Currency: e.Currency, Words: words,
			Account: model.RepeatAccount{ID: e.Account, Name: names[e.Account]}}
		payments = append(payments, rules.Purchase{ID: e.ID(), Key: key, Name: merchant, Day: e.Day(), Amount: e.Amount})
	}

	out := []model.Repeat{}
	inParts := map[model.Repeat]int{} // those whose payments are parts of a line, and that line
	// No id of a stream is given out, so there is nothing to key with a secret.
	for _, g := range rules.FindRegular(payments, today, nil) {
		if g.Flag == model.RegularStopped {
			continue
		}
		r := found[g.Key]
		// One payment paired by chance does not make a payee an account of one's own.
		moves, to := 0, ""
		for _, paid := range g.Taken {
			if other, is := own[paid.ID]; is {
				moves++
				to = cmp.Or(names[other], to)
			}
		}
		if r.Own = 2*moves > len(g.Taken); r.Own && r.Incoming {
			continue
		}
		if r.Own && to != "" && s.merchants[r.Words].Custom == "" {
			r.Title = transferWords + to
		}
		name := []rune(g.Name)
		r.Name = strings.TrimSpace(string(name[:min(len(name), maxRepeatName)]))
		r.Amount = g.Amount
		if g.Cadence == model.CadenceWeekly {
			r.Every, r.Weekday = model.EveryWeek, g.Rhythm.Day
		} else {
			r.Every, r.Monthday = model.EveryMonth, g.Rhythm.Day
			// Month-ends of 30 days would otherwise name the 30th.
			if !slices.ContainsFunc(payments, func(p rules.Purchase) bool { return paidAs(g, p) && p.Day.AddDays(1)[8:] != "01" }) {
				r.Monthday = 31
			}
		}
		out = append(out, r)
		// The latest may still wait for the rest of its bill.
		for _, paid := range g.Taken[max(0, len(g.Taken)-2):] {
			if line, is := parts[paid.ID]; is {
				inParts[r] = line
			}
		}
	}
	out, covering := uncovered(out, plan.stored.Lines)
	out = slices.DeleteFunc(out, func(r model.Repeat) bool {
		line, is := inParts[r]
		if is {
			covering[line] = true
		}
		return is
	})
	lookalikes(out, plan.stored.Lines, covering)
	_, convert, old, failed := s.planConverter(ctx, plan.stored.Lines, today)
	for i := range out {
		if out[i].AmountNow = worthNow(convert, out[i].Amount, out[i].Currency); out[i].AmountNow != nil {
			out[i].RateDay = old[out[i].Currency]
		}
	}
	slices.SortStableFunc(out, func(a, b model.Repeat) int {
		if a.Incoming != b.Incoming {
			if a.Incoming {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Amount, a.Amount), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Account.ID, b.Account.ID))
	})
	return out, failed()
}

// lookalikeDays is how far from a line's day a payment may come and still look like the line's own.
const lookalikeDays = 3

// lookalikes names on the repeats, none of which a line covers, the line that may already be the payment. Only a line
// that covers none of its own, by its index not in covering, and that falls due more than once is named: one in its
// account whose words tell the payee apart though the amount is another, or else one on another account with the same
// amount and rhythm on about its day. A yearly line may be the sum of what the bank takes more often, so for it the
// account and the payee alone count. A line answers for one repeat, its payee first and then the nearest day.
// Nothing is left out for it, since it cannot be told.
func lookalikes(repeats []model.Repeat, lines []model.PlanLine, covering map[int]bool) {
	type pair struct{ line, repeat, elsewhere, days int }
	var pairs []pair
	for i, l := range lines {
		if covering[i] || l.Every == model.EveryOnce {
			continue
		}
		line := planner.Line{Incoming: l.Incoming, Name: l.Name, Amount: l.Amount, Varies: l.Varies, Words: l.Words}
		for j, r := range repeats {
			if r.Own || l.Incoming != r.Incoming || l.Currency != r.Currency {
				continue
			}
			days := 31
			if l.Every == r.Every {
				days = daysApart(l, r)
			}
			switch _, apart := tellsApart(line, r); {
			case l.Account == r.Account.ID:
				if apart && (l.Every == model.EveryYear || !about(r.Amount, l.Amount)) {
					pairs = append(pairs, pair{i, j, 0, days})
				}
			case l.Every == r.Every && l.Amount == r.Amount && days <= lookalikeDays:
				pairs = append(pairs, pair{i, j, 1, days})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.elsewhere, b.elsewhere), cmp.Compare(a.days, b.days))
	})
	used := map[int]bool{}
	for _, x := range pairs {
		if !used[x.line] && repeats[x.repeat].Like == "" {
			used[x.line], repeats[x.repeat].Like = true, lines[x.line].Name
		}
	}
}

// daysApart counts the days between a line's and a repeat's, round the week or the month.
func daysApart(l model.PlanLine, r model.Repeat) int {
	a, b, round := l.Monthday, r.Monthday, 31
	if l.Every == model.EveryWeek {
		a, b, round = l.Weekday, r.Weekday, 7
	}
	d := max(a-b, b-a)
	return min(d, round-d)
}

// movesOfOnesOwn gives, by id, the entries that move money between two accounts of one person, each with the account
// to name it by, as Account.Hash, or "" where that is not known. owner has whose each of the accounts is.
func movesOfOnesOwn(entries []model.SeenEntry, accounts []model.Account, owner map[string]int64) map[string]string {
	all := model.Ledger{Accounts: accounts}
	for _, e := range entries {
		all.Entries = append(all.Entries, e.Entry)
	}
	moved, named := rules.Moves(all), rules.MoveNamer(all)
	own := map[string]string{}
	for _, e := range entries {
		// With no other side told, only the bank's own words for a move say it is one.
		if other, is := moved[[2]string{e.Account, e.Key}]; is && (other == "" || owner[other] == owner[e.Account]) {
			own[e.ID()] = named(e.Entry, other)
		}
	}
	return own
}

// paidAs says the payment is one of the monthly ones: of its payee and amount, on its day or near enough for a
// weekend or a holiday. A payee may pay twice a month.
func paidAs(g rules.Regular, p rules.Purchase) bool {
	if p.Key != g.Key || p.Amount != g.Amount && (g.Previous == nil || p.Amount != *g.Previous) {
		return false
	}
	day := planner.Line{Every: model.EveryMonth, Monthday: g.Rhythm.Day}
	return len(day.Due(p.Day.AddDays(-4), p.Day.AddDays(4))) > 0
}

// uncovered leaves out the repeats that the plan covers, and tells by their index the lines that cover one. A line covers all the repeats of a payee that together make
// its amount, as a rent in halves or by the week, and else one at most, the best match first, by words, then amount, account and day.
func uncovered(repeats []model.Repeat, lines []model.PlanLine) ([]model.Repeat, map[int]bool) {
	type pair struct {
		line, repeat, words, elsewhere, days int
		off                                  model.Cents
	}
	var pairs []pair
	used, taken := map[int]bool{}, map[int]bool{}
	for i, l := range lines {
		line := planner.Line{Incoming: l.Incoming, Name: l.Name, Amount: l.Amount, Varies: l.Varies, Account: l.Account, Words: l.Words}
		payees := map[string][]int{} // the repeats the line's words tell apart, by their payee's words
		var order []string
		for j, r := range repeats {
			if l.Incoming != r.Incoming || l.Currency != r.Currency {
				continue
			}
			payment := planner.Payment{Amount: r.Amount, Words: r.Words}
			if !r.Incoming {
				payment.Amount = -r.Amount
			}
			words, fits := line.Fit(r.Account.ID, payment)
			// The payee the line was taught stays its own, however it is now ticked off and however often.
			kept := line.Learned(r.Words) && (l.ByHand || l.Account == "" || l.Account == r.Account.ID)
			apartWords, apart := tellsApart(line, r)
			if apart {
				if payees[r.Words] == nil {
					order = append(order, r.Words)
				}
				payees[r.Words] = append(payees[r.Words], j)
			}
			near := apart && 4*max(l.Amount-r.Amount, r.Amount-l.Amount) <= l.Amount
			switch {
			case kept:
				words = 0
			case fits && l.Every == r.Every:
			case near:
				words = apartWords
			default:
				continue
			}
			days := 31
			if l.Every == r.Every {
				days = max(l.Monthday-r.Monthday, r.Monthday-l.Monthday, l.Weekday-r.Weekday, r.Weekday-l.Weekday)
			}
			elsewhere := 0
			if l.Account != r.Account.ID {
				elsewhere = 1
			}
			pairs = append(pairs, pair{i, j, words, elsewhere, days, max(l.Amount-r.Amount, r.Amount-l.Amount)})
		}
		for _, payee := range order {
			parts := payees[payee]
			whole := slices.ContainsFunc(parts, func(j int) bool { return about(repeats[j].Amount, l.Amount) })
			// A month holds four or five of a week's payments.
			if j := slices.IndexFunc(parts, func(j int) bool {
				r := repeats[j]
				return !taken[j] && r.Every == model.EveryWeek && (about(4*r.Amount, l.Amount) || about(5*r.Amount, l.Amount))
			}); j >= 0 && !used[i] && l.Every == model.EveryMonth && !whole {
				used[i], taken[parts[j]] = true, true
			}
			if !used[i] && makeUp(repeats, parts, taken, l.Amount) {
				used[i] = true
				for _, j := range parts {
					taken[j] = true
				}
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.words, b.words), cmp.Compare(a.off, b.off), cmp.Compare(a.elsewhere, b.elsewhere),
			cmp.Compare(a.days, b.days))
	})
	for _, x := range pairs {
		if !used[x.line] && !taken[x.repeat] {
			used[x.line], taken[x.repeat] = true, true
		}
	}
	out := []model.Repeat{}
	for j, r := range repeats {
		if !taken[j] {
			out = append(out, r)
		}
	}
	return out, used
}

// tellsApart says that the line's words tell the repeat's payee apart, in whatever account it is, and how well.
// Only such words let a line take double its amount, so that is what it is asked.
func tellsApart(line planner.Line, r model.Repeat) (words int, apart bool) {
	line.Account = r.Account.ID
	double := planner.Payment{Amount: 2 * line.Amount, Words: r.Words}
	if !r.Incoming {
		double.Amount = -double.Amount
	}
	return line.Fit(r.Account.ID, double)
}

// makeUp says that the repeats are parts of the amount: several, none taken yet and none the whole of it by itself,
// which add up to it within 1%.
func makeUp(repeats []model.Repeat, parts []int, taken map[int]bool, amount model.Cents) bool {
	var sum model.Cents
	for _, j := range parts {
		r := repeats[j]
		if taken[j] || about(r.Amount, amount) {
			return false
		}
		sum += r.Amount
	}
	return len(parts) > 1 && about(sum, amount)
}

// about says that a sum is the amount, within 1%.
func about(sum, amount model.Cents) bool {
	return 100*max(amount-sum, sum-amount) <= amount
}
