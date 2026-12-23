package model

import (
	"context"
	"errors"
	"time"
)

// Why the price source could not be used. Their text never holds the key, the address or the answer.
var (
	ErrKeyRefused    = errors.New("the price source refused the key")
	ErrNoLookups     = errors.New("no more price lookups today")
	ErrUnknownSymbol = errors.New("the price source knows no such symbol")
	ErrPriceSource   = errors.New("the price source cannot be reached or understood")
	ErrNoPriceKey    = errors.New("there is no key for the price source")
	ErrTooSoon       = errors.New("the price source was asked too often at once, try again in a minute")
)

// PriceErrorFor is err as p may be told it. A member learns only whether prices are looked up, so to
// them a refused key is no key.
func PriceErrorFor(p Person, err error) error {
	if !p.Admin && errors.Is(err, ErrKeyRefused) {
		return ErrNoPriceKey
	}
	return err
}

// ProbeSymbol is the source's documentation symbol. It is asked when nobody holds any, so that the key's
// state never says whether someone holds shares.
const ProbeSymbol = "IBM"

// Micros is a price in millionths of a unit of its currency.
type Micros int64

// Close is the price a share closed at on a day.
type Close struct {
	Day   Date
	Price Micros
}

// Listing is one share on one exchange, as a search gives it.
type Listing struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Exchange string `json:"exchange"`
	Currency string `json:"currency"` // as the source writes it, GBX included
}

// Quote is a closing price. Its Currency is never GBX, which is GBP by 100.
type Quote struct {
	Price    Micros `json:"price"`
	Currency string `json:"currency"`
	Day      Date   `json:"day"`
}

// PriceRow is what the store keeps for one symbol. The Listing's Currency is as the source writes it, while
// Price is in pounds where that is GBX.
type PriceRow struct {
	Listing
	Price      Micros // 0 before the first price
	Day        Date   // of Price
	AskedAt    time.Time
	AnsweredAt time.Time // when the last round that gave a price began
}

// FirstLook is a holding made since the round began, which waits for a price of its own.
type FirstLook struct {
	Asset  string
	Owner  int64
	Symbol string
	Made   time.Time
}

// HistoryLook is a holding whose weekly or monthly closes are still to be fetched.
type HistoryLook struct {
	Asset   string
	Listing Listing // its symbol and, as the source writes it, the currency
	Made    time.Time
	Weekly  bool // still to be fetched
	Monthly bool
}

type KeyState string

const (
	KeyNone    KeyState = "none"
	KeyWorking KeyState = "working"
	KeyRefused KeyState = "refused"
	KeyUntried KeyState = "untried" // kept, but the source could not be asked yet
	KeyUsedUp  KeyState = "used-up" // the source said it gives no more that day
)

// KeyStatus is what the admin is told about the key. It never says how many lookups were used, as that
// would tell how many holdings others have.
type KeyStatus struct {
	State    KeyState `json:"state"`
	LookedUp *Date    `json:"looked_up"` // the day a daily round last brought a price, never a time; null before any
}

// PriceKey is the key and what is known of it. The zero value says there is none.
type PriceKey struct {
	Key      string
	State    KeyState  // any but KeyNone
	LookedUp time.Time // when the day of the round that last brought a price began
	Round    time.Time // when the day of the last daily round began, whatever came of it
}

// PriceStore is the stored side of Prices. The key is kept in a file of its own, never in the database.
type PriceStore interface {
	// HeldSymbols gives what the round that began then has still to ask: each symbol of an asset made by then,
	// or ProbeSymbol when there is none, longest waiting first. One never asked has a PriceRow with no price.
	HeldSymbols(ctx context.Context, round time.Time) ([]PriceRow, error)
	// SavePrice adds or changes the row of its symbol; what p leaves empty stays as it was. Every holder sees
	// it, so only the round may call it.
	SavePrice(ctx context.Context, p PriceRow) error
	// MarkAsked sets when a symbol was last asked, whatever came of it.
	MarkAsked(ctx context.Context, symbol string, at time.Time) error
	// TakeLookup counts one call of that UTC day, before it is made, against the loop's share or people's.
	// false says that share is used up. Earlier days are forgotten.
	TakeLookup(ctx context.Context, day Date, forLoop bool) (bool, error)
	// EndLookups uses up both shares of the day, as when the source says there are no more.
	EndLookups(ctx context.Context, day Date) error
	// LoopLookupsLeft is how much of the loop's share of that UTC day is left.
	LoopLookupsLeft(ctx context.Context, day Date) (int, error)
	// DropUnheld forgets the rows of symbols no asset holds, but for ProbeSymbol.
	DropUnheld(ctx context.Context) error
	// FirstLooks gives the assets made since the round began then that were not looked up yet, oldest first.
	FirstLooks(ctx context.Context, round time.Time) ([]FirstLook, error)
	// SaveFirst keeps what a first look gave on that asset alone, a price or none and its daily closes, and ends
	// its wait. An asset removed, made anew or given one meanwhile is left as it is.
	SaveFirst(ctx context.Context, f FirstLook, p PriceRow, daily ...Close) error
	// SaveDaily gives a round's closes, oldest first, to each asset of symbol made by then. One whose closes end
	// before these begin has days missing, so its weekly and monthly closes are due again.
	// A holding that cannot see a newer price kept gets the last close as its own first price.
	SaveDaily(ctx context.Context, symbol string, round time.Time, closes []Close) error
	// HistoryDue gives the assets that lack weekly or monthly closes, have a known listing and were not tried
	// since the round began then: longest untried first, then oldest.
	HistoryDue(ctx context.Context, round time.Time) ([]HistoryLook, error)
	// SaveWeekly and SaveMonthly add the closes to that asset alone and end its wait for that series. An asset
	// removed or made anew meanwhile gets nothing.
	SaveWeekly(ctx context.Context, h HistoryLook, closes []Close, at time.Time) error
	SaveMonthly(ctx context.Context, h HistoryLook, closes []Close, at time.Time) error
	// MarkHistoryTried keeps that the asset's history could not be had, so it waits for the next round.
	MarkHistoryTried(ctx context.Context, h HistoryLook, at time.Time) error
	PriceKey(ctx context.Context) (PriceKey, error)
	SetPriceKey(ctx context.Context, k PriceKey) error
	RemovePriceKey(ctx context.Context) error
}

type askerKey struct{}

// Asking says whom a Search or a Price is for: only a person's own earlier lookups may spare them a search.
func Asking(ctx context.Context, p Person) context.Context {
	return context.WithValue(ctx, askerKey{}, p.ID)
}

// Asker is that person's ID, 0 where none was said.
func Asker(ctx context.Context) int64 {
	id, _ := ctx.Value(askerKey{}).(int64)
	return id
}

// Prices is internal/prices: it asks the source for people, keeps the day's prices and holds the key.
type Prices interface {
	// Search and Price give ErrNoPriceKey, ErrKeyRefused, ErrNoLookups, ErrTooSoon or ErrPriceSource.
	Search(ctx context.Context, ticker string) ([]Listing, error)
	// Price always asks the source, so it may give ErrUnknownSymbol too. It takes the symbol alone: what the
	// symbol is listed in comes from the source and never from the caller.
	Price(ctx context.Context, symbol string) (Quote, error)
	// On says there is a key, which is all a member may learn of it.
	On(ctx context.Context) bool
	Status(ctx context.Context) (KeyStatus, error)
	// KeepShown puts on each holding still waiting for its first look the price its owner was shown for that listing
	// in the last day, so that it is not looked up again. With ctx from Asking, on that person's holdings alone.
	KeepShown(ctx context.Context) error
	// SetKey tries the key first. A refused one is not kept and gives ErrKeyRefused; one that could not be
	// tried is kept as untried.
	SetKey(ctx context.Context, key string) (KeyStatus, error)
	RemoveKey(ctx context.Context) error
}
