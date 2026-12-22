package view

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

const (
	// lastDays is when the admin starts to hear that a bank's access is ending.
	lastDays = 7
	// staleAfter is how old figures may be before the page asks for fresh ones by itself.
	staleAfter = 15 * time.Minute
)

// sight is everything as one person may see it at one moment.
type sight struct {
	ledger model.Ledger // without entries or traces: only money reaches those
	people []model.Person
	owners map[model.Way]int64
	me     model.Person
	at     time.Time // in the person's time zone
	money  money
	// goalRules are money's own rules, for the goals in goalLedger, which was read with ledger.
	goalRules  model.GoalRules
	goalLedger model.GoalLedger
	rates      model.Rates // nil: no rate is known
	// earliest is the oldest day any entry read so far has; usedBefore the ways of the purchases the tracking
	// start leaves out, each with its network when one of them says.
	earliest   model.Date
	usedBefore map[model.Way]string
	// categories and merchants are the ledger's categories by id and merchant rules by MerchantKey.
	categories map[int64]model.Category
	merchants  map[string]model.Merchant
	// attachments are the notes and receipt versions by account and entry key.
	attachments map[[2]string]model.Attachment
	// names are the labels this person reads where one differs from what is kept, by Account.Hash.
	names map[string]string
	// moved is, by Purchase.ID, the other side of each row that beyond found to move money between accounts,
	// and own the person's accounts, by Account.Hash.
	moved map[string]string
	own   map[string]bool
}

// theirs says that a move between accounts has neither side among the person's own.
func (s *sight) theirs(p model.Purchase, account string) bool {
	return p.Kind == model.KindMove && !s.own[account] && !s.own[s.moved[p.ID]]
}

func (s *sight) name(a model.Account) string { return cmp.Or(s.names[a.Hash], a.Name) }

// ownNames counts a bank's " (2)" among the accounts the person may see alone, so that no name tells of another.
func ownNames(accounts []model.Account, person int64) map[string]string {
	seen := slices.DeleteFunc(slices.Clone(accounts), func(a model.Account) bool {
		return !a.Counts && a.Owner != person && !slices.Contains(a.Viewers, person)
	})
	numbered := func(a model.Account) (label string, n int) {
		suffix := repeated.FindString(a.Name)
		n, err := strconv.Atoi(strings.Trim(suffix, " ()"))
		if err != nil {
			n = 1
		}
		return strings.TrimSuffix(a.Name, suffix), n
	}
	names := map[string]string{}
	for _, a := range seen {
		label, n := numbered(a)
		if n == 1 {
			continue
		}
		place := 1
		for _, b := range seen {
			if other, m := numbered(b); b.Connection == a.Connection && other == label && m < n {
				place++
			}
		}
		if place > 1 {
			label = fmt.Sprintf("%s (%d)", label, place)
		}
		names[a.Hash] = label
	}
	return names
}

func isAdmin(p model.Person) bool { return p.Admin }

func (v *View) look(ctx context.Context, p model.Person) (*sight, error) {
	return v.lookAs(ctx, func(one model.Person) bool { return one.ID == p.ID })
}

func (v *View) lookAs(ctx context.Context, who func(model.Person) bool) (*sight, error) {
	people, err := v.store.People(ctx)
	if err != nil {
		return nil, err
	}
	me := slices.IndexFunc(people, who)
	if me < 0 {
		return nil, ErrNobody
	}
	ctx = model.WithTimeZone(ctx, model.EffectiveTimeZone(people[me].TimeZone, ctx))
	owners, err := v.store.Owners(ctx)
	if err != nil {
		return nil, err
	}
	l, goals, at, err := v.ledgers(ctx)
	if err != nil {
		return nil, err
	}
	days := v.rateDays(ctx, l, at)
	seenByAdmin := adminsNames(l, people)
	r := rules.NewWithGoals(seenByAdmin, at, days, goals)
	attached, err := v.store.Attachments(ctx)
	if err != nil {
		return nil, err
	}
	s := &sight{ledger: l, attachments: attached, people: people, owners: owners, me: people[me], at: at, rates: v.fx,
		money:      within(people[me].LookBack, r, l.Installation.TrackFrom),
		categories: map[int64]model.Category{}, merchants: map[string]model.Merchant{},
		goalRules: r, goalLedger: goals,
		names: ownNames(l.Accounts, people[me].ID)}
	for _, c := range l.Categories {
		s.categories[c.ID] = c
	}
	for _, m := range l.Merchants {
		s.merchants[m.Merchant] = m
	}
	for _, e := range l.Entries {
		if s.earliest == "" || e.Day() < s.earliest {
			s.earliest = e.Day()
		}
	}
	if from := l.Installation.TrackFrom; from != "" && r.Hidden(from) > 0 {
		whole := seenByAdmin
		whole.Installation.TrackFrom = ""
		s.usedBefore = map[model.Way]string{}
		for _, b := range rules.NewWith(whole, at, days).Spending() {
			if b.Day() < from {
				if s.usedBefore[b.Way] == "" {
					s.usedBefore[b.Way] = b.Card.Network
				}
			}
		}
	}
	s.ledger.Entries, s.ledger.Traces = nil, nil
	return s, nil
}

// adminsNames is the ledger without the names of the accounts the admin cannot see, so that no figure names one:
// the rules then use the statement's words.
func adminsNames(l model.Ledger, people []model.Person) model.Ledger {
	admin := people[0].ID
	l.Accounts = slices.Clone(l.Accounts)
	for i, a := range l.Accounts {
		if !a.Counts && a.Owner != admin && !slices.Contains(a.Viewers, admin) {
			l.Accounts[i].Name = ""
		}
	}
	return l
}

// ledger gives what is stored, and the moment in the time zone the request works in.
func (v *View) ledger(ctx context.Context) (model.Ledger, time.Time, error) {
	l, err := v.store.Ledger(ctx)
	if err != nil {
		return l, time.Time{}, err
	}
	return l, v.now().In(model.TimeZone(ctx)), nil
}

// ledgers is ledger with the goals', both of one moment.
func (v *View) ledgers(ctx context.Context) (model.Ledger, model.GoalLedger, time.Time, error) {
	if v.goals == nil {
		l, at, err := v.ledger(ctx)
		return l, model.GoalLedger{}, at, err
	}
	l, g, err := v.goals.ReadGoals(ctx)
	if err != nil {
		return l, g, time.Time{}, err
	}
	return l, g, v.now().In(model.TimeZone(ctx)), nil
}

func (s *sight) connection(id int64) (model.Connection, bool) {
	i := slices.IndexFunc(s.ledger.Connections, func(c model.Connection) bool { return c.ID == id })
	if i < 0 {
		return model.Connection{}, false
	}
	return s.ledger.Connections[i], true
}

func (s *sight) reachable(a model.Account) bool {
	c, ok := s.connection(a.Connection)
	return ok && c.Connected(s.at)
}

func (s *sight) counting() []model.Account {
	return slices.DeleteFunc(slices.Clone(s.ledger.Accounts), func(a model.Account) bool { return !a.Counts })
}

func (s *sight) inFigures() bool {
	return slices.ContainsFunc(s.ledger.Accounts, model.Account.InFigures)
}

func (s *sight) state() model.PageState {
	counting := s.counting()
	switch {
	case len(counting) == 0:
		return model.StateNew
	case slices.ContainsFunc(counting, func(a model.Account) bool { return !s.reachable(a) }):
		return model.StateDisconnected
	// One whose bank gives entries and no balance, or refuses it, is in Missing: only one not read yet is waited for.
	case !s.inFigures() && slices.ContainsFunc(counting, func(a model.Account) bool {
		return a.LastRead.IsZero() && a.State == model.AccountOpen
	}):
		return model.StateLoading
	}
	return model.StateLive
}

func (s *sight) accountNames(which func(model.Account) bool) []string {
	names := []string{}
	for _, a := range s.ledger.Accounts {
		if which(a) {
			names = append(names, s.name(a))
		}
	}
	return names
}

// banks names those of the accounts that count, or while none does, to the admin, those connected.
func (s *sight) banks() []string {
	counting := s.counting()
	names := []string{}
	for _, c := range s.ledger.Connections {
		named := len(counting) == 0 && s.me.Admin || slices.ContainsFunc(counting, func(a model.Account) bool { return a.Connection == c.ID })
		if named && !slices.Contains(names, c.Bank.Name) {
			names = append(names, c.Bank.Name)
		}
	}
	return names
}

// oldestRead is of the accounts in the figures the one whose balance was read longest ago, or while none is any that counts.
func (s *sight) oldestRead() (model.Account, bool) {
	in := slices.DeleteFunc(s.counting(), func(a model.Account) bool { return !a.InFigures() })
	if len(in) == 0 {
		in = s.counting()
	}
	if len(in) == 0 {
		return model.Account{}, false
	}
	return slices.MinFunc(in, func(a, b model.Account) int { return a.BalanceRead.Compare(b.BalanceRead) }), true
}

func (s *sight) updated(read time.Time) *time.Time {
	if read.IsZero() {
		return nil
	}
	t := read.UTC().Truncate(time.Second)
	return &t
}

func (s *sight) freshness() model.Freshness {
	a, ok := s.oldestRead()
	if !ok {
		return model.Freshness{}
	}
	f := model.Freshness{}
	if a.InFigures() {
		f.Updated = s.updated(a.BalanceRead)
		f.AgeSeconds = max(0, int64(s.at.Sub(a.BalanceRead)/time.Second))
	}
	if c, ok := s.connection(a.Connection); ok && c.Connected(s.at) && s.at.Before(c.NextTry) {
		next := c.NextTry.UTC()
		f.NextTry = &next
	}
	return f
}

// due says that a bank may be asked now for an account that counts whose figures are missing or old. It goes by
// the entries and by the bank's last try: a bank asked just now that gave no balance, or nothing for an account,
// would give the same again. An account the bank refuses waits for the admin, not for another try.
func (s *sight) due() bool {
	for _, a := range s.counting() {
		c, ok := s.connection(a.Connection)
		if ok && c.Connected(s.at) && !s.at.Before(c.NextTry) && a.UID != "" && a.State == model.AccountOpen &&
			s.at.Sub(a.LastRead) > staleAfter && s.at.Sub(c.LastTry) > staleAfter {
			return true
		}
	}
	return false
}

func (s *sight) accessEnds(c model.Connection) model.Date {
	if c.AccessEnds.IsZero() {
		return ""
	}
	return model.DateOf(c.AccessEnds.In(s.at.Location()))
}

// access names the banks whose access has ended or is ending. Only the admin hears of one with no
// account that counts behind it, or of one that has not ended yet.
func (s *sight) access() []model.BankAccess {
	out := []model.BankAccess{}
	for _, c := range s.ledger.Connections {
		if !slices.ContainsFunc(s.ledger.Accounts, func(a model.Account) bool { return a.Connection == c.ID }) {
			continue
		}
		b := model.BankAccess{
			Connection: c.ID, Bank: c.Bank.Name, Ended: !c.Connected(s.at),
			Counts: slices.ContainsFunc(s.counting(), func(a model.Account) bool { return a.Connection == c.ID }),
		}
		if !b.Ended {
			b.DaysLeft = model.DateOf(s.at).DaysTo(s.accessEnds(c))
		}
		if (b.Ended || b.DaysLeft <= lastDays) && (s.me.Admin || b.Ended && b.Counts) {
			out = append(out, b)
		}
	}
	return out
}

func (s *sight) figures(sum model.PeriodSum) *model.PeriodFigures {
	out := &model.PeriodFigures{PeriodSum: sum, Days: []model.Day{}}
	for _, b := range s.money.spending() {
		if b.Day() < sum.First || b.Day() > sum.Last {
			continue
		}
		if n := len(out.Days); n == 0 || out.Days[n-1].Date != b.Day() {
			out.Days = append(out.Days, model.Day{Date: b.Day()})
		}
		day := &out.Days[len(out.Days)-1]
		day.Purchases = append(day.Purchases, s.purchase(b))
		day.Total += b.Spent()
	}
	if sum.Ago == 0 {
		now := s.money.rules.Now()
		if s.state() == model.StateDisconnected {
			now.Pace = nil
		}
		now.GoalsWaiting = s.goalsWaiting()
		out.Now = &now
	}
	return out
}

// leftover is what this person is offered of the last period's leftover: nothing when that period is further
// back than they may look.
func (s *sight) leftover() *model.GoalLeftover {
	if offer := s.goalRules.Leftover(); offer != nil && offer.Last >= s.money.since {
		return offer
	}
	return nil
}

// goalsWaiting says that a leftover waits, or that Extra could pay for a goal.
func (s *sight) goalsWaiting() bool {
	return s.leftover() != nil || slices.ContainsFunc(s.goalLedger.Goals, func(g model.Goal) bool {
		row, err := s.goalRules.Goal(g.ID) // ErrNotFound for a removed one
		return err == nil && row.Ready
	})
}

// owner is worked out anew each time, so that a way of paying that changes hands takes its earlier purchases along.
func (s *sight) owner(w model.Way) int64 {
	id, ok := s.owners[w]
	if ok && slices.ContainsFunc(s.people, func(p model.Person) bool { return p.ID == id }) {
		return id
	}
	return s.people[0].ID // the admin
}

// categoryList is every category, in the order they were made.
func (s *sight) categoryList() []model.Category {
	if s.ledger.Categories == nil {
		return []model.Category{}
	}
	return s.ledger.Categories
}

func face(p model.Person) model.Face {
	f := model.Face{ID: p.ID, Name: p.Name, Admin: p.Admin, Colour: p.Colour}
	if p.Picture != "" {
		f.Picture = fmt.Sprintf("/api/people/%d/picture?v=%s", p.ID, p.Picture)
	}
	return f
}

func faces(people []model.Person) []model.Face {
	out := make([]model.Face, 0, len(people))
	for _, p := range people {
		out = append(out, face(p))
	}
	return out
}

func detail(p model.Person) model.PersonDetail {
	return model.PersonDetail{Face: face(p), Email: p.Email, LookBack: p.LookBack, Currency: p.Currency, TimeZone: p.TimeZone}
}
