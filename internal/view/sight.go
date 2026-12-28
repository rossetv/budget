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
	// cards are the names of the cards that have one, by last four digits.
	cards map[string]string
	// seenAccounts is what seen gives, read once.
	seenAccounts []seenAccount
	// rateDays are the day rates read for this request.
	rateDays *keptDays
	// read are the entries entries has read, by the person they were read as.
	read map[int64]readEntries
	// visible are the accounts the person may see, by Account.Hash: an account as they see it no longer says who else does.
	visible map[string]bool
	// names are the labels this person reads where one differs from what is kept, by Account.Hash.
	names map[string]string
	// shorts are the short names that differ from shortName's, by Account.Hash: see shortNames.
	shorts map[string]string
	// told are the names of the accounts that count, by Account.Hash. They are told apart over all of those, so
	// that an account has one name in every list: the pages match them by it.
	told map[string]string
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

// maySee says that the person sees the account, and with it what its owner calls it.
func maySee(a model.Account, person int64) bool {
	return a.Counts || a.Owner == person || slices.Contains(a.Viewers, person)
}

// called gives what an account is called for the person looking, and its look: the owner's name and icon where
// they may see it, else bank, the label the place shows, and neither.
func (s *sight) called(a model.Account, bank string) (string, model.AccountLook) {
	if !s.visible[a.Hash] {
		return bank, model.AccountLook{}
	}
	look := model.AccountLook{Icon: a.Icon}
	if !model.ValidAccountIcon(look.Icon) {
		look.Icon = model.AccountIcons[0]
	}
	if a.Given == "" {
		return bank, look
	}
	a.Name = s.name(a)
	look.BankName = shortName(a)
	return a.Given, look
}

// short is what an account the owner has not named is called where its number is shown apart.
func (s *sight) short(a model.Account) string { return cmp.Or(s.shorts[a.Hash], shortName(a)) }

// shortNames keeps the currency in the short name of accounts that have no ending to tell them apart, and counts
// those of one bank that are still alike. Only accounts the person may see take part, so that no name tells of another.
func (s *sight) shortNames() map[string]string {
	type one struct {
		hash, name, currency, bank string
		n                          int
	}
	var all []one
	currencies := map[string]string{}
	mixed := map[string]bool{}
	for _, a := range s.ledger.Accounts {
		if !s.visible[a.Hash] || a.Ending() != "" {
			continue
		}
		a.Name = s.name(a)
		suffix := repeated.FindString(a.Name)
		n, _ := strconv.Atoi(strings.Trim(suffix, " ()"))
		name := strings.TrimSuffix(shortName(a), suffix)
		if first, ok := currencies[name]; ok && first != a.Currency {
			mixed[name] = true
		}
		currencies[name] = a.Currency
		c, _ := s.connection(a.Connection)
		all = append(all, one{a.Hash, name, a.Currency, c.Bank.Name, n})
	}
	// The same order on every load, keeping the one the bank's labels are numbered in.
	slices.SortFunc(all, func(a, b one) int { return cmp.Or(cmp.Compare(a.n, b.n), cmp.Compare(a.hash, b.hash)) })
	out, taken := map[string]string{}, map[[2]string]bool{}
	for _, a := range all {
		name := a.name
		if mixed[name] && a.currency != "" {
			name += " (" + a.currency + ")"
		}
		told := name
		for n := 2; taken[[2]string{a.bank, told}]; n++ {
			told = fmt.Sprintf("%s (%d)", name, n)
		}
		out[a.hash], taken[[2]string{a.bank, told}] = told, true
	}
	return out
}

// ownNames counts a bank's " (2)" among the accounts the person may see alone, so that no name tells of another.
func ownNames(accounts []model.Account, person int64) map[string]string {
	seen := slices.DeleteFunc(slices.Clone(accounts), func(a model.Account) bool {
		return !maySee(a, person)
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
	kept := &keptDays{}
	days := v.rateDays(ctx, kept, l, at)
	seenByAdmin := adminsNames(l, people)
	r := rules.NewWithGoals(seenByAdmin, at, days, goals)
	attached, err := v.store.Attachments(ctx)
	if err != nil {
		return nil, err
	}
	cards, err := v.store.CardNames(ctx)
	if err != nil {
		return nil, err
	}
	s := &sight{ledger: l, cards: cards, attachments: attached, people: people, owners: owners, me: people[me], at: at, rates: v.fx,
		money:      within(people[me], r, l),
		categories: map[int64]model.Category{}, merchants: map[string]model.Merchant{},
		goalRules: r, goalLedger: goals, read: map[int64]readEntries{}, rateDays: kept,
		names: ownNames(l.Accounts, people[me].ID), visible: map[string]bool{}}
	for _, a := range l.Accounts {
		s.visible[a.Hash] = maySee(a, s.me.ID)
		// The accounts read apart from the ledger are named from it too.
		s.names[a.Hash] = s.name(a)
	}
	s.shorts = s.shortNames()
	s.told = s.toldApart(s.counting(), func(a model.Account) string {
		// With no ending to add, the name is the account list's, which counts the private ones too.
		if a.Ending() == "" {
			return s.short(a)
		}
		return s.name(a)
	})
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
		if !maySee(a, admin) {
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
	return knownLabels(l), v.now().In(model.TimeZone(ctx)), nil
}

// knownLabels takes the end of a bank's own id out of the labels that were saved with it, and numbers those
// left alike, as a bank's labels are.
func knownLabels(l model.Ledger) model.Ledger {
	l.Accounts = slices.Clone(l.Accounts)
	type label struct {
		connection int64
		name       string
	}
	taken := map[label]bool{}
	var cut []int
	for i, a := range l.Accounts {
		name := strings.TrimSuffix(a.Name, repeated.FindString(a.Name))
		if tail := "ending " + a.Tail(); a.Ending() == "" && a.Tail() != "" && strings.HasSuffix(name, tail) {
			l.Accounts[i].Name = cmp.Or(strings.TrimSuffix(strings.TrimSuffix(name, tail), ", "), "Account")
			cut = append(cut, i)
		} else {
			taken[label{a.Connection, a.Name}] = true
		}
	}
	for _, i := range cut {
		a := &l.Accounts[i]
		name := a.Name
		for n := 2; taken[label{a.Connection, a.Name}]; n++ {
			a.Name = fmt.Sprintf("%s (%d)", name, n)
		}
		taken[label{a.Connection, a.Name}] = true
	}
	return l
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
	return knownLabels(l), g, v.now().In(model.TimeZone(ctx)), nil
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

// unticked is a page that is new although a bank is connected.
func (s *sight) unticked() bool {
	return s.state() == model.StateNew && slices.ContainsFunc(s.ledger.Connections, func(c model.Connection) bool { return c.Connected(s.at) })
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

// countingNames lists, as told has them, the names of those accounts that count.
func (s *sight) countingNames(which func(model.Account) bool, told map[string]string) []string {
	names := []string{}
	for _, a := range s.counting() {
		if which(a) {
			names = append(names, told[a.Hash])
		}
	}
	return names
}

// toldApart gives what each of these accounts is called, by its hash, with something after it where two are called
// the same: the ending of the number, or for one with no known ending the bank's name, its currency or a count.
// It takes only accounts whose names are about to be shown, so that no ending tells of another.
func (s *sight) toldApart(accounts []model.Account, bank func(model.Account) string) map[string]string {
	names, count := map[string]string{}, map[string]int{}
	for _, a := range accounts {
		names[a.Hash], _ = s.called(a, bank(a))
		count[names[a.Hash]]++
	}
	var unnumbered []model.Account
	taken := map[string]bool{}
	for _, a := range accounts {
		if count[names[a.Hash]] > 1 {
			if a.Ending() == "" {
				unnumbered = append(unnumbered, a)
				continue
			}
			names[a.Hash] += " ending " + a.Ending()
		}
		taken[names[a.Hash]] = true
	}
	// withBank adds the bank's name where the one shown is the owner's, which only who sees the account is given.
	withBank := func(a model.Account) string {
		name := names[a.Hash]
		if !s.visible[a.Hash] || a.Given == "" {
			return name
		}
		a.Name = s.name(a)
		return name + " (" + shortName(a) + ")"
	}
	withCurrency := func(a model.Account) string { return names[a.Hash] + " (" + a.Currency + ")" }
	alike := map[string]int{}
	for _, a := range unnumbered {
		alike[withBank(a)]++
		alike[withCurrency(a)]++
	}
	slices.SortFunc(unnumbered, func(a, b model.Account) int { return cmp.Compare(a.Hash, b.Hash) })
	for _, a := range unnumbered {
		name := names[a.Hash]
		if told := withBank(a); alike[told] == 1 {
			name = told
		} else if a.Currency != "" && alike[withCurrency(a)] == 1 {
			name = withCurrency(a)
		}
		told := name
		for n := 2; taken[told]; n++ {
			told = fmt.Sprintf("%s (%d)", name, n)
		}
		names[a.Hash], taken[told] = told, true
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
func (s *sight) leftover() *model.GoalLeftover { return offered(s.goalRules, s.money) }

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
