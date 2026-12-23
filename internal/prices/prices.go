package prices

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	pace  = 1500 * time.Millisecond
	every = time.Minute
	// How many listings from each person's lookups are kept to spare them another search.
	remembered = 100
	// How long a price a person was shown may still be put on their holding.
	shownFor = 24 * time.Hour
)

// caller is who a call is made for. The loop's and people's calls have shares of their own, and only the
// round's change what the admin is told of the key, or it would show what people did.
type caller int

const (
	byPerson caller = iota
	byLoop          // the loop, outside that: a holding just added
	byRound         // the daily round, at its first look or a later one
)

// lookup is a listing a person looked up, with the price they were shown for it, if any.
type lookup struct {
	model.Listing
	price model.Micros
	day   model.Date
	at    time.Time // of the price
}

// Service is a model.Prices.
type Service struct {
	store model.PriceStore
	src   *Source
	now   func() time.Time
	log   *slog.Logger

	// pace and every are fields so that tests need not wait.
	pace, every time.Duration

	// mu keeps calls apart, as the source refuses two at once, and keeps a key that was removed
	// from being written back by a call that was under way.
	mu   sync.Mutex
	last time.Time

	// Only the loop uses this: the round, by when it began, in which a symbol, or an asset at its first look, was
	// last told it came too soon.
	retried map[string]time.Time
	// Only the loop uses this: the round in which the source last failed a history call.
	historyFailed time.Time
	// refused is a key the source turned down since the round began, which the loop leaves alone until the
	// next. Guarded by mu.
	refused string

	// seen is what each person's lookups last returned, oldest first. It is never shared, and the loop's own
	// searches stay out, as a lookup that needed no search would say what someone else holds or looked up.
	seenMu sync.Mutex
	seen   map[int64][]lookup
}

var _ model.Prices = (*Service)(nil)

// New makes the service. base is the source's address, DefaultBase for the real one; now is the clock.
// Nothing is looked up by itself until Run.
func New(store model.PriceStore, base string, now func() time.Time, log *slog.Logger) *Service {
	return &Service{
		store: store, src: NewSource(base), now: now, log: log,
		pace: pace, every: every, retried: map[string]time.Time{}, seen: map[int64][]lookup{},
	}
}

func (s *Service) Search(ctx context.Context, ticker string) ([]model.Listing, error) {
	var found []model.Listing
	err := s.ask(ctx, byPerson, func(key string) (err error) {
		found, err = s.src.Search(ctx, key, strings.TrimSpace(ticker))
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, l := range found {
		s.remember(model.Asker(ctx), lookup{Listing: l})
	}
	return found, nil
}

func (s *Service) remember(person int64, l lookup) {
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	seen := s.seen[person]
	if i := slices.IndexFunc(seen, func(old lookup) bool { return old.Symbol == l.Symbol }); i >= 0 {
		// A later search takes nothing from the price shown before it.
		if l.price == 0 {
			l.price, l.day, l.at = seen[i].price, seen[i].day, seen[i].at
		}
		seen = slices.Delete(seen, i, i+1)
	}
	seen = append(seen, l)
	s.seen[person] = seen[max(0, len(seen)-remembered):]
}

// recall gives the latest of the person's lookups of symbol that ok takes.
func (s *Service) recall(person int64, symbol string, ok func(lookup) bool) (lookup, bool) {
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	for _, l := range slices.Backward(s.seen[person]) {
		if l.Symbol == symbol && ok(l) {
			return l, true
		}
	}
	return lookup{}, false
}

func anyLookup(lookup) bool { return true }

// find searches for exactly this symbol, as only a search says what it is listed in.
func (s *Service) find(ctx context.Context, who caller, symbol string) (model.Listing, error) {
	var found []model.Listing
	err := s.ask(ctx, who, func(key string) (err error) {
		found, err = s.src.Search(ctx, key, symbol)
		return err
	})
	if err != nil {
		return model.Listing{}, err
	}
	i := slices.IndexFunc(found, func(l model.Listing) bool { return l.Symbol == symbol })
	if i < 0 {
		return model.Listing{}, model.ErrUnknownSymbol
	}
	return found[i], nil
}

func (s *Service) Price(ctx context.Context, symbol string) (model.Quote, error) {
	if !s.On(ctx) {
		return model.Quote{}, model.ErrNoPriceKey
	}
	who := model.Asker(ctx)
	seen, ok := s.recall(who, symbol, anyLookup)
	l := seen.Listing
	if !ok {
		var err error
		if l, err = s.find(ctx, byPerson, symbol); err != nil {
			return model.Quote{}, err
		}
		// Even if no price comes, so that the first look at the holding need not search again.
		s.remember(who, lookup{Listing: l})
	}
	// Nothing is stored: it would show on the page of whoever holds the symbol.
	c, err := s.quote(ctx, byPerson, l, s.now())
	if err != nil {
		return model.Quote{}, err
	}
	s.remember(who, lookup{Listing: l, price: model.Micros(c.Price), day: c.Day, at: s.now()})
	return model.Quote{Price: model.Micros(c.Price), Currency: Currency(l.Currency), Day: c.Day}, nil
}

func (s *Service) KeepShown(ctx context.Context) error {
	who := model.Asker(ctx)
	looks, err := s.store.FirstLooks(ctx, roundStart(s.now()))
	if err != nil {
		return err
	}
	fresh := func(l lookup) bool { return l.price != 0 && s.now().Sub(l.at) < shownFor }
	for _, f := range looks {
		if who != 0 && f.Owner != who {
			continue
		}
		if l, ok := s.recall(f.Owner, f.Symbol, fresh); ok {
			if err := s.store.SaveFirst(ctx, f, model.PriceRow{Listing: l.Listing, Price: l.price, Day: l.day}); err != nil {
				return err
			}
		}
	}
	return nil
}

// series makes one call for a series of l, one of the source's methods, before the day of the round now falls in.
func (s *Service) series(ctx context.Context, who caller, of func(context.Context, string, string, string, time.Time) ([]Close, error), l model.Listing, now time.Time) (closes []model.Close, err error) {
	err = s.ask(ctx, who, func(key string) error {
		got, err := of(ctx, key, l.Symbol, l.Currency, now)
		for _, c := range got {
			closes = append(closes, model.Close{Day: c.Day, Price: model.Micros(c.Price)})
		}
		return err
	})
	return closes, err
}

// quote asks for the last close of l before the day of the round now falls in.
func (s *Service) quote(ctx context.Context, who caller, l model.Listing, now time.Time) (c Close, err error) {
	err = s.ask(ctx, who, func(key string) (err error) {
		c, err = s.src.Daily(ctx, key, l.Symbol, l.Currency, now)
		return err
	})
	return c, err
}

// ask makes one call with the stored key and, in a round, keeps what it says of the key.
func (s *Service) ask(ctx context.Context, who caller, call func(key string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.store.PriceKey(ctx)
	if err != nil {
		return err
	}
	if k.Key == "" {
		return model.ErrNoPriceKey
	}
	var answer error
	err = s.spend(ctx, who != byPerson, func() error {
		answer = call(k.Key)
		return answer
	})
	if who != byRound {
		return err
	}
	was := k
	switch {
	case err == nil:
		k.State = model.KeyWorking
	case errors.Is(answer, model.ErrKeyRefused):
		k.State = model.KeyRefused
	// Only the source's own word: our share running out goes by how many symbols are held.
	case errors.Is(answer, model.ErrNoLookups):
		k.State = model.KeyUsedUp
	}
	if k != was {
		if err := s.store.SetPriceKey(ctx, k); err != nil {
			return err
		}
	}
	return err
}

// spend makes one call, and for a person a second one if the first came too soon; the loop waits for
// its next look instead. The caller holds mu.
func (s *Service) spend(ctx context.Context, forLoop bool, call func() error) error {
	err := s.spendOne(ctx, forLoop, call)
	if !forLoop && errors.Is(err, model.ErrTooSoon) {
		return s.spendOne(ctx, forLoop, call)
	}
	return err
}

// spendOne waits its turn, counts one lookup and makes the call.
func (s *Service) spendOne(ctx context.Context, forLoop bool, call func() error) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(s.last.Add(s.pace))):
	}
	day := model.DateOf(s.now().UTC())
	ok, err := s.store.TakeLookup(ctx, day, forLoop)
	if err != nil {
		return err
	}
	if !ok {
		return model.ErrNoLookups
	}
	err = call()
	s.last = time.Now()
	if errors.Is(err, model.ErrNoLookups) {
		if err := s.store.EndLookups(ctx, day); err != nil {
			return err
		}
	}
	return err
}

func (s *Service) On(ctx context.Context) bool {
	k, err := s.store.PriceKey(ctx)
	if err != nil {
		s.log.Error("the price key could not be read", "err", err)
	}
	return k.Key != ""
}

func (s *Service) Status(ctx context.Context) (model.KeyStatus, error) {
	k, err := s.store.PriceKey(ctx)
	if err != nil || k.Key == "" {
		return model.KeyStatus{State: model.KeyNone}, err
	}
	st := model.KeyStatus{State: k.State}
	if !k.LookedUp.IsZero() {
		day := model.DateOf(k.LookedUp.UTC())
		st.LookedUp = &day
	}
	return st, nil
}

func (s *Service) SetKey(ctx context.Context, key string) (model.KeyStatus, error) {
	if err := s.tryAndKeep(ctx, strings.TrimSpace(key)); err != nil {
		return model.KeyStatus{}, err
	}
	return s.Status(ctx)
}

func (s *Service) tryAndKeep(ctx context.Context, key string) error {
	if key == "" {
		return model.ErrKeyRefused
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.store.PriceKey(ctx)
	if err != nil {
		return err
	}
	k := model.PriceKey{Key: key, State: model.KeyWorking, LookedUp: old.LookedUp, Round: old.Round}
	var answer error
	err = s.spend(ctx, false, func() error {
		_, answer = s.src.Daily(ctx, key, model.ProbeSymbol, "USD", s.now())
		return answer
	})
	switch {
	case err == nil:
	case errors.Is(answer, model.ErrNoLookups):
		k.State = model.KeyUsedUp
	case errors.Is(err, model.ErrNoLookups), errors.Is(err, model.ErrPriceSource), errors.Is(err, model.ErrUnknownSymbol), errors.Is(err, model.ErrTooSoon):
		k.State = model.KeyUntried
	default:
		return err
	}
	s.refused = ""
	return s.store.SetPriceKey(ctx, k)
}

func (s *Service) RemoveKey(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.RemovePriceKey(ctx)
}

// Run looks for prices that are due, again and again until ctx ends.
func (s *Service) Run(ctx context.Context) {
	for {
		s.pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.every):
		}
	}
}

// pass asks for what the round has still to ask, and then for the holdings made since it began. What it logs
// names no symbol and no number of them, which are private to those who hold them.
func (s *Service) pass(ctx context.Context) {
	// One time for the whole pass, as one that crosses into the next round still belongs to this one.
	now := s.now()
	since := roundStart(now)
	if err := s.store.DropUnheld(ctx); err != nil {
		s.log.Error("share prices were not looked up", "err", err)
		return
	}
	// Also for a holding added by a way that did not ask for this itself.
	if err := s.KeepShown(ctx); err != nil {
		s.log.Error("a share price was not kept", "err", err)
	}
	k, err := s.store.PriceKey(ctx)
	if err != nil {
		s.log.Error("share prices were not looked up", "err", err)
		return
	}
	if k.Key == "" {
		return
	}
	first := k.Round.Before(since)
	if first {
		if err := s.startRound(ctx, since); err != nil {
			s.log.Error("share prices were not looked up", "err", err)
			return
		}
	} else if k.State == model.KeyRefused || k.Key == s.refusedKey() {
		// A refused key would be refused again at every look; the next round asks once more.
		return
	}
	done, err := s.round(ctx, first, k.Key, now)
	if done {
		var looked error
		done, looked = s.firstLooks(ctx, k.Key, now)
		err = errors.Join(err, looked)
	}
	if err != nil {
		s.log.Error("a share price was not looked up", "err", err)
	}
	if done {
		if err := s.histories(ctx, k.Key, now); err != nil {
			s.log.Error("a share's price history was not looked up", "err", err)
		}
	}
}

// round asks for every symbol the round has still to ask, longest waiting first, and says whether it came to the
// end of them. Its error is one of the failures on the way.
func (s *Service) round(ctx context.Context, first bool, key string, now time.Time) (done bool, failed error) {
	since := roundStart(now)
	due, err := s.store.HeldSymbols(ctx, since)
	if err != nil {
		return false, err
	}
	for i, row := range due {
		// The look that tries the key is made whatever is left, or the key's state would tell how many are held.
		if !first || i > 0 {
			if spare, err := s.spare(ctx, now); err != nil || !spare {
				return false, errors.Join(failed, err)
			}
		}
		err := s.lookUp(ctx, row, now)
		if noMore(ctx, err) {
			return false, failed
		}
		if err != nil {
			failed = err
		}
		// Left due for one more try on a later look; only one, or it could eat the day's lookups.
		if errors.Is(err, model.ErrTooSoon) && !s.retried[row.Symbol].Equal(since) {
			s.retried[row.Symbol] = since
			return false, failed
		}
		// A refusal is the key's failure and not the symbol's, which stays due.
		if errors.Is(err, model.ErrKeyRefused) {
			s.setRefused(key)
			return false, failed
		}
		if err != nil {
			if err := s.store.MarkAsked(ctx, row.Symbol, now); err != nil {
				return false, err
			}
		}
		if errors.Is(err, model.ErrTooSoon) {
			return false, failed
		}
	}
	return true, failed
}

// noMore says that no call was made or that no other would be answered, so what was asked stays due.
func noMore(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, model.ErrNoPriceKey) || errors.Is(err, model.ErrNoLookups)
}

// firstLooks asks once for each holding made since the round began, and says whether it came to the end of
// them. The answer, or that none came, is that holding's alone: given to another of the same symbol, it would
// tell its owner that somebody else holds it.
func (s *Service) firstLooks(ctx context.Context, key string, now time.Time) (done bool, failed error) {
	since := roundStart(now)
	looks, err := s.store.FirstLooks(ctx, since)
	if err != nil {
		return false, err
	}
	for _, f := range looks {
		if spare, err := s.spare(ctx, now); err != nil || !spare {
			return false, errors.Join(failed, err)
		}
		row, daily, err := s.firstLook(ctx, f, now)
		if noMore(ctx, err) {
			return false, failed
		}
		if err != nil {
			failed = err
		}
		// Neither is the holding's own failure, so it goes on waiting; after a second "too soon" it does not.
		if errors.Is(err, model.ErrKeyRefused) {
			s.setRefused(key)
			return false, failed
		}
		if errors.Is(err, model.ErrTooSoon) && !s.retried[f.Asset].Equal(since) {
			s.retried[f.Asset] = since
			return false, failed
		}
		if err := s.store.SaveFirst(ctx, f, row, daily...); err != nil {
			return false, err
		}
	}
	return true, failed
}

// firstLook gives what the source lists the symbol in even when no price comes.
func (s *Service) firstLook(ctx context.Context, f model.FirstLook, now time.Time) (model.PriceRow, []model.Close, error) {
	seen, ok := s.recall(f.Owner, f.Symbol, anyLookup)
	l := seen.Listing
	if !ok {
		var err error
		if l, err = s.find(ctx, byLoop, f.Symbol); err != nil {
			return model.PriceRow{}, nil, err
		}
	}
	daily, err := s.series(ctx, byLoop, s.src.DailySeries, l, now)
	row := model.PriceRow{Listing: l}
	if err == nil {
		last := daily[len(daily)-1]
		row.Price, row.Day = last.Price, last.Day
	}
	return row, daily, err
}

// histories fetches the weekly and monthly closes that holdings lack, one holding after another, with what the
// day's round leaves. Each holding's are asked for it alone, as what another of the same symbol has would tell of it.
func (s *Service) histories(ctx context.Context, key string, now time.Time) (failed error) {
	since := roundStart(now)
	if s.historyFailed.Equal(since) {
		return nil
	}
	due, err := s.store.HistoryDue(ctx, since)
	if err != nil {
		return err
	}
	for _, h := range due {
		tried, more, err := s.history(ctx, key, h, now)
		// The app is stopping: a call it cut off is no failure, and nothing more can be kept.
		if ctx.Err() != nil {
			return nil
		}
		// One failure stands for all, as a line for each would tell how many holdings there are.
		if err != nil {
			failed = err
		}
		if tried {
			if err := s.store.MarkHistoryTried(ctx, h, now); err != nil {
				return errors.Join(failed, err)
			}
		}
		if !more {
			break
		}
	}
	return failed
}

// history fetches what one holding lacks. tried says that a call was made for it which waits for the next round
// to be made again, and more that the next holding may have its turn.
func (s *Service) history(ctx context.Context, key string, h model.HistoryLook, now time.Time) (tried, more bool, failed error) {
	since := roundStart(now)
	more = true
	sourceFailed := false
	for _, part := range []struct {
		lacking bool
		of      func(context.Context, string, string, string, time.Time) ([]Close, error)
		save    func(context.Context, model.HistoryLook, []model.Close, time.Time) error
	}{{h.Weekly, s.src.Weekly, s.store.SaveWeekly}, {h.Monthly, s.src.Monthly, s.store.SaveMonthly}} {
		if !part.lacking {
			continue
		}
		// Calls counted on the day of the next round are all the round's until it has had them.
		if _, waiting := s.beforeRound(since); waiting {
			more = false
			break
		}
		closes, err := s.series(ctx, byLoop, func(ctx context.Context, key, symbol, listedIn string, now time.Time) ([]Close, error) {
			tried = true
			return part.of(ctx, key, symbol, listedIn, now)
		}, h.Listing, now)
		if noMore(ctx, err) {
			more = false
			break
		}
		if err == nil {
			if err = part.save(ctx, h, closes, now); err == nil {
				continue
			}
		}
		failed = err
		if errors.Is(err, model.ErrUnknownSymbol) {
			continue
		}
		// It may be this one series that cannot be had, so the holding's other one is still tried.
		if errors.Is(err, model.ErrPriceSource) {
			sourceFailed = true
			continue
		}
		more = false
		if errors.Is(err, model.ErrKeyRefused) {
			s.setRefused(key)
		}
		if errors.Is(err, model.ErrTooSoon) {
			// One more try on a later look, unless the source has already failed this holding.
			if retry := h.Asset + " history"; !sourceFailed && !s.retried[retry].Equal(since) {
				s.retried[retry], tried = since, false
			} else {
				sourceFailed = true
			}
		}
		break
	}
	// A source that fails would take every call of the day, one holding after another.
	if sourceFailed {
		s.historyFailed, more = since, false
	}
	return tried, more, failed
}

// A look at a holding's price takes two calls at most, the search and the price.
const lookCalls = 2

// beforeRound gives the day a call made now is counted on, and whether a round after the one that began at since
// is still to come on it. The clock says it, as a pass may run past midnight, or sleep through more than a day.
func (s *Service) beforeRound(since time.Time) (day model.Date, waiting bool) {
	day = model.DateOf(s.now().UTC())
	return day, day != model.DateOf(since)
}

// spare says whether a look leaves the next round what it needs of the same day's lookups, which start again
// at midnight. Without it, a round caught up at night, or holdings added then, would keep the round at 06:00 from
// asking, and prices a day behind.
func (s *Service) spare(ctx context.Context, now time.Time) (bool, error) {
	since := roundStart(now)
	day, waiting := s.beforeRound(since)
	if !waiting {
		return true, nil
	}
	left, err := s.store.LoopLookupsLeft(ctx, day)
	if err != nil {
		return false, err
	}
	due, err := s.store.HeldSymbols(ctx, since)
	if err != nil {
		return false, err
	}
	coming, err := s.store.HeldSymbols(ctx, since.AddDate(0, 0, 1))
	if err != nil {
		return false, err
	}
	need := lookCalls
	for _, row := range coming {
		added := row.AskedAt.IsZero() && !slices.ContainsFunc(due, func(d model.PriceRow) bool { return d.Symbol == row.Symbol })
		if added {
			continue // held only since this round began, so the next one asks for it last
		}
		need++
		if row.Currency == "" {
			need++
		}
	}
	return left >= need, nil
}

func (s *Service) refusedKey() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refused
}

func (s *Service) setRefused(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused = key
}

// startRound notes that the day's round began, which tries a refused key again.
func (s *Service) startRound(ctx context.Context, since time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused = ""
	k, err := s.store.PriceKey(ctx)
	if err != nil || k.Key == "" {
		return err
	}
	k.Round = since
	return s.store.SetPriceKey(ctx, k)
}

// notePriced keeps the day a round last brought a price. No other lookup moves it, as that would say that
// somebody added or picked a share.
func (s *Service) notePriced(ctx context.Context, since time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, err := s.store.PriceKey(ctx)
	if err != nil || k.Key == "" || k.LookedUp.Equal(since) {
		return err
	}
	k.LookedUp = since
	return s.store.SetPriceKey(ctx, k)
}

// lookUp gets one symbol's daily closes for the round: the last is the price every holder sees, and all go to
// each holding the round is for. A symbol whose listing is not known is searched for first, as only the search
// says whether it is listed in pence.
func (s *Service) lookUp(ctx context.Context, kept model.PriceRow, now time.Time) error {
	l := kept.Listing
	if l.Currency == "" {
		var err error
		if l, err = s.find(ctx, byRound, l.Symbol); err != nil {
			return err
		}
		if err := s.store.SavePrice(ctx, model.PriceRow{Listing: l}); err != nil {
			return err
		}
	}
	daily, err := s.series(ctx, byRound, s.src.DailySeries, l, now)
	if err != nil {
		return err
	}
	if err := s.store.SaveDaily(ctx, l.Symbol, roundStart(now), daily); err != nil {
		return err
	}
	last := daily[len(daily)-1]
	// A source that has lost its latest days does not take the price back to an older one.
	if last.Day < kept.Day {
		if err := s.store.MarkAsked(ctx, l.Symbol, now); err != nil {
			return err
		}
		// It still counts: had the symbol no kept price, the same answer would.
		return s.notePriced(ctx, roundStart(now))
	}
	// Answered as of the round's start: an answer that comes late is no one's who was added since then.
	if err := s.store.SavePrice(ctx, model.PriceRow{
		Listing: l, Price: last.Price, Day: last.Day, AskedAt: now, AnsweredAt: roundStart(now),
	}); err != nil {
		return err
	}
	return s.notePriced(ctx, roundStart(now))
}
