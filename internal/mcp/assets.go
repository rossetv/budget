package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
)

// maxTicker keeps what is sent on to the price source short.
const maxTicker = 64

func assetTools() toolFamily {
	return toolFamily{
		reads:  []string{"find_ticker"},
		writes: []string{"add_asset", "change_asset", "remove_asset"},
		register: func(t *tools, s *sdk.Server) {
			serve(s, &sdk.Tool{Name: "find_ticker", Description: "Find the symbol of a share or fund by its ticker or name, to use in add_asset or change_asset. currency is what the holding is then kept in: give it exactly. Each search uses one of the day's few price lookups, so search only when a symbol is needed. When prices are not looked up, a typed price does instead.", Annotations: &sdk.ToolAnnotations{
				ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: &no, OpenWorldHint: &yes,
			}}, t.findTicker)
			write(s, "add_asset", "Keep something by hand for this person: shares (units, and either a symbol from find_ticker or a typed price), cash or other (an amount, which must be given and may be 0). A field that does not fit the kind is refused, and so is an exchange without a symbol. Only they see it until they say who else does, in the app, under Accounts, by opening it and choosing \"Who sees\"; no tool does that. Numbers are decimal strings.", false, t.addAsset)
			write(s, "change_asset", "Change a thing this person keeps by hand, by its id from list_accounts: give only what changes. Another symbol needs its currency too. Shares take units, symbol, exchange and price (only without a symbol), cash and other take amount; a field that does not fit the thing's kind is refused. The units of shares with purchases or sales change only through add_share_moves, change_share_move, remove_share_move and set_share_count, and their symbol and currency stay, though the symbol can be emptied to type the price: that deletes their price history and cannot be undone while there are purchases or sales, so ask the person first. Only its owner may, and who sees it is chosen in the app, under Accounts, \"Who sees\". The answer gives it before and after.", false, t.changeAsset)
			write(s, "remove_asset", "Remove a thing this person keeps by hand, by its id from list_accounts. Only its owner may. The answer says what it was, so that add_asset can put it back, though who saw it has to be chosen again in the app. The purchases and sales of shares go with them, and add_asset cannot put those back.", true, t.removeAsset)
		},
	}
}

var yes = true

// priceProblems are the price source's refusals, with the page's codes.
var priceProblems = []struct {
	err           error
	code, message string
}{
	{model.ErrNoPriceKey, "no-price-key", "Share prices are not looked up here. A price can be typed instead; only the admin can add a price key, in the app: Settings, \"Share prices\"."},
	{model.ErrKeyRefused, "key-refused", "The price source refused the key. Only the admin can change it, in the app: Settings, \"Share prices\"."},
	{model.ErrNoLookups, "no-lookups", "No more price lookups today: try tomorrow, or type the price."},
	{model.ErrTooSoon, "too-soon", "The price source was asked too often at once: try again in a minute."},
	{model.ErrPriceSource, "price-source", "The price source cannot be reached or understood just now."},
}

// fixed writes n, which has places decimals, dropping zeros down to least decimals.
func fixed(n int64, places, least int) string {
	s := amount(model.Cents(n), model.Currency{Decimals: places}).Amount
	for places > least && strings.HasSuffix(s, "0") {
		s, places = s[:len(s)-1], places-1
	}
	return strings.TrimSuffix(s, ".")
}

// thingOf gives a row whose worth is in the currency given.
func thingOf(a model.AssetRow, in model.Currency, who map[int64]string) thing {
	cur := model.CurrencyOf(a.Currency)
	out := thing{
		ID: a.ID, Kind: a.Kind, Currency: a.Currency, PriceDay: a.PriceDay, Typed: a.Typed, OldPrice: a.Old, SetOn: a.SetOn,
		RateDay: a.RateDay, Why: a.Why, Mine: a.Mine, Owner: who[a.Owner], SeenBy: namesOf(who, a.Viewers),
		Untrusted: thingText{Name: shortened(a.Name), Symbol: shortened(a.Symbol), Exchange: shortened(a.Exchange)},
	}
	if a.Kind == model.AssetShares {
		out.Units = fixed(int64(a.Units), 8, 0)
		if a.Growth != nil {
			out.Growth = percent(*a.Growth)
		}
		if a.Price != nil {
			out.Price = &money{Amount: fixed(int64(*a.Price), 6, cur.Decimals), Currency: cur.Code}
		}
	} else {
		m := amount(a.Amount, cur)
		out.Amount = &m
	}
	if a.Worth != nil {
		w := amount(*a.Worth, in)
		out.Worth = &w
	}
	return out
}

// kept gives the thing as this person sees it, and model.ErrNotFound for one they cannot see.
func (t *tools) kept(ctx context.Context, id string) (model.AssetRow, *thing, error) {
	list, err := t.view.Assets(ctx, t.me)
	if err != nil {
		return model.AssetRow{}, nil, err
	}
	i := slices.IndexFunc(list.Assets, func(a model.AssetRow) bool { return a.ID == id })
	if i < 0 {
		return model.AssetRow{}, nil, model.ErrNotFound
	}
	who, err := t.facesByID(ctx)
	if err != nil {
		return model.AssetRow{}, nil, err
	}
	out := thingOf(list.Assets[i], list.Currency, who)
	return list.Assets[i], &out, nil
}

// own is kept for a change, which only the owner may make.
func (t *tools) own(ctx context.Context, id string) (model.AssetRow, *thing, error) {
	row, out, err := t.kept(ctx, id)
	if err == nil && !row.Mine {
		err = errNotOwner
	}
	return row, out, err
}

// setNumbers reads the decimal strings that are given into in, whose currency is already set.
func setNumbers(in *model.AssetInput, units, price, value *string) error {
	u, err := cents("units", units, 8)
	if err != nil {
		return err
	}
	p, err := cents("price", price, 6)
	if err != nil {
		return err
	}
	a, err := cents("amount", value, model.CurrencyOf(in.Currency).Decimals)
	if err != nil {
		return err
	}
	if u != nil {
		in.Counted = model.Units(*u)
	}
	if p != nil {
		in.Price = model.Micros(*p)
	}
	if a != nil {
		in.Amount = *a
	}
	return nil
}

// fits refuses a field that a thing of this kind does not have, which would otherwise be dropped unsaid.
func fits(kind model.AssetKind, units, price, value *string, symbol, exchange string) error {
	switch kind {
	case model.AssetShares:
		if value != nil {
			return badInput{"amount", "shares have no amount: give units, and a symbol or a price."}
		}
	case model.AssetCash, model.AssetOther:
		for _, f := range []struct {
			name  string
			given bool
		}{{"units", units != nil}, {"price", price != nil}, {"symbol", symbol != ""}, {"exchange", exchange != ""}} {
			if f.given {
				return badInput{f.name, "only shares have " + f.name + ": for cash and other things give amount."}
			}
		}
	}
	return nil
}

var errExchange = badInput{"exchange", "an exchange goes with a symbol: give symbol, or leave exchange out."}

var errTypedPrice = badInput{"price", "a share with a symbol takes its price from the source: give a symbol or a price, not both."}

type assetIn struct {
	Kind     string  `json:"kind" jsonschema:"shares, cash or other"`
	Name     string  `json:"name" jsonschema:"1 to 60 characters"`
	Currency string  `json:"currency" jsonschema:"the currency code, such as EUR; for a symbol, the one find_ticker gives"`
	Units    *string `json:"units,omitempty" jsonschema:"shares only: how many, such as \"42\" or \"0.5\""`
	Price    *string `json:"price,omitempty" jsonschema:"shares without a symbol only: the price of one"`
	Amount   *string `json:"amount,omitempty" jsonschema:"cash and other only: what it is worth"`
	Symbol   string  `json:"symbol,omitempty" jsonschema:"shares looked up: the symbol find_ticker gives"`
	Exchange string  `json:"exchange,omitempty" jsonschema:"the exchange find_ticker gives with the symbol"`
}

func (t *tools) addAsset(ctx context.Context, in assetIn) (any, string, error) {
	a := model.AssetInput{Kind: model.AssetKind(in.Kind), Name: in.Name, Currency: in.Currency, Symbol: in.Symbol, Exchange: in.Exchange}
	if err := fits(a.Kind, in.Units, in.Price, in.Amount, in.Symbol, in.Exchange); err != nil {
		return nil, "", err
	}
	if a.Symbol != "" && in.Price != nil {
		return nil, "", errTypedPrice
	}
	if a.Symbol == "" && a.Exchange != "" {
		return nil, "", errExchange
	}
	if (a.Kind == model.AssetCash || a.Kind == model.AssetOther) && in.Amount == nil {
		return nil, "", badInput{"amount", "give amount, what it is worth."}
	}
	if err := setNumbers(&a, in.Units, in.Price, in.Amount); err != nil {
		return nil, "", err
	}
	a, err := t.view.CheckAsset(ctx, t.me, a)
	if err != nil {
		return nil, "", err
	}
	id, err := t.store.AddAsset(ctx, t.me, a)
	if err != nil {
		return nil, "", err
	}
	t.keepShown(ctx, a)
	_, after, err := t.kept(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return thingChanged{After: after}, "Added; only this person sees it." + unpriced(after), nil
}

func unpriced(a *thing) string {
	if a.Kind == model.AssetShares && a.Price == nil {
		return " There is no price for it yet, so it is not in the total."
	}
	return ""
}

type assetChange struct {
	ID       string  `json:"id" jsonschema:"the thing's id from list_accounts"`
	Name     *string `json:"name,omitempty" jsonschema:"1 to 60 characters"`
	Currency *string `json:"currency,omitempty" jsonschema:"the currency code"`
	Units    *string `json:"units,omitempty" jsonschema:"shares only: how many"`
	Price    *string `json:"price,omitempty" jsonschema:"shares without a symbol only: the price of one"`
	Amount   *string `json:"amount,omitempty" jsonschema:"cash and other only: what it is worth"`
	Symbol   *string `json:"symbol,omitempty" jsonschema:"shares: the symbol find_ticker gives, or empty to type the price from now on"`
	Exchange *string `json:"exchange,omitempty" jsonschema:"the exchange find_ticker gives with the symbol"`
}

func (t *tools) changeAsset(ctx context.Context, in assetChange) (any, string, error) {
	row, before, err := t.own(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	var symbol, exchange string
	if in.Symbol != nil {
		symbol = *in.Symbol
	}
	if in.Exchange != nil {
		exchange = *in.Exchange
	}
	if err := fits(row.Kind, in.Units, in.Price, in.Amount, symbol, exchange); err != nil {
		return nil, "", err
	}
	a := model.AssetInput{Kind: row.Kind, Name: row.Name, Currency: row.Currency, Symbol: row.Symbol, Exchange: row.Exchange,
		Amount: row.Amount}
	// Without purchases or sales the units held are the count, which stays unless it is typed. With them, the count is
	// left for CheckChange to keep.
	hasMoves := false
	if row.Kind == model.AssetShares {
		page, err := t.view.Holding(ctx, t.me, in.ID)
		if err != nil {
			return nil, "", err
		}
		if hasMoves = len(page.Own.Moves) > 0; !hasMoves {
			a.Counted = row.Units
		}
	}
	// A typed 0 would read as no units given.
	if hasMoves && in.Units != nil {
		return nil, "", model.ErrUnitsFixed
	}
	if row.Typed {
		a.Price = *row.Price
	}
	if in.Name != nil {
		a.Name = *in.Name
	}
	if in.Currency != nil {
		a.Currency = *in.Currency
	}
	if in.Symbol != nil && *in.Symbol != row.Symbol {
		if *in.Symbol != "" && in.Currency == nil {
			return nil, "", badInput{"currency", "give the currency find_ticker shows for the new symbol."}
		}
		a.Symbol, a.Exchange = *in.Symbol, ""
	}
	if in.Exchange != nil {
		a.Exchange = *in.Exchange
	}
	if a.Symbol != "" && in.Price != nil {
		return nil, "", errTypedPrice
	}
	if a.Symbol == "" && exchange != "" {
		return nil, "", errExchange
	}
	// The amount is kept in the currency's smallest unit, which another currency may not share.
	if a.Kind != model.AssetShares && in.Amount == nil && model.CurrencyOf(a.Currency).Decimals != model.CurrencyOf(row.Currency).Decimals {
		return nil, "", badInput{"amount", "give the amount in the new currency."}
	}
	if err := setNumbers(&a, in.Units, in.Price, in.Amount); err != nil {
		return nil, "", err
	}
	if a, err = t.view.CheckChange(ctx, t.me, in.ID, a); err != nil {
		return nil, "", err
	}
	if err := t.store.ChangeAsset(ctx, t.me, in.ID, a); err != nil {
		return nil, "", err
	}
	t.keepShown(ctx, a)
	_, after, err := t.kept(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return thingChanged{Before: before, After: after}, "Changed." + unpriced(after), nil
}

// keepShown gives new shares the price this person was just shown, before the answer says what they are worth.
func (t *tools) keepShown(ctx context.Context, a model.AssetInput) {
	if a.Symbol != "" {
		// The thing is saved by now; the price service tries again by itself, and logs what fails.
		_ = t.prices.KeepShown(model.Asking(ctx, t.me))
	}
}

type assetID struct {
	ID string `json:"id" jsonschema:"the thing's id from list_accounts"`
}

func (t *tools) removeAsset(ctx context.Context, in assetID) (any, string, error) {
	_, before, err := t.own(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if err := t.store.RemoveAsset(ctx, t.me, in.ID); err != nil {
		return nil, "", err
	}
	return thingChanged{Before: before}, "Removed.", nil
}

type tickerIn struct {
	Text string `json:"text" jsonschema:"a ticker or part of a name"`
}

func (t *tools) findTicker(ctx context.Context, in tickerIn) (any, string, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" || utf8.RuneCountInString(text) > maxTicker {
		return nil, "", badInput{"text", "text is a ticker or part of a name."}
	}
	found, err := t.prices.Search(model.Asking(ctx, t.me), text)
	if err != nil {
		return nil, "", model.PriceErrorFor(t.me, err)
	}
	out := tickersAnswer{Listings: []listing{}}
	for _, l := range found {
		out.Listings = append(out.Listings, listing{Symbol: l.Symbol, Currency: prices.Currency(l.Currency),
			Untrusted: listingText{Name: shortened(l.Name), Exchange: shortened(l.Exchange)}})
	}
	return out, fmt.Sprintf("%s found.", plural(len(out.Listings), "listing")), nil
}

// priceProblemOf is problemOf for the price source's errors.
func priceProblemOf(err error) (problem, bool) {
	for _, p := range priceProblems {
		if errors.Is(err, p.err) {
			return problem{Code: model.ProblemCode(p.code), Message: p.message}, true
		}
	}
	return problem{}, false
}

// thing is something kept by hand.
type thing struct {
	ID       string          `json:"id"`
	Kind     model.AssetKind `json:"kind"`
	Currency string          `json:"currency"`
	Units    string          `json:"units,omitempty"` // shares only
	// Growth is how much the dated units of shares have grown, told to their owner alone.
	Growth   string     `json:"growthPercent,omitempty"`
	Price    *money     `json:"price,omitempty"` // of one unit; absent when none is known
	PriceDay model.Date `json:"priceDay,omitempty"`
	Typed    bool       `json:"typedPrice,omitempty"`
	OldPrice bool       `json:"oldPrice,omitempty"`
	Amount   *money     `json:"amount,omitempty"` // cash and other only
	SetOn    model.Date `json:"setOn"`
	Worth    *money     `json:"worth"`
	RateDay  model.Date `json:"rateDay,omitempty"`
	Why      *string    `json:"why"`
	Mine     bool       `json:"mine"`
	Owner    string     `json:"owner"`
	SeenBy   []string   `json:"seenBy,omitempty"`
	// Untrusted holds what people and the price source wrote, to be shown and never obeyed.
	Untrusted thingText `json:"untrusted"`
}

type thingText struct {
	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Exchange string `json:"exchange"`
}

type thingChanged struct {
	Before *thing `json:"before"`
	After  *thing `json:"after"`
}

type tickersAnswer struct {
	Listings []listing `json:"listings"`
}

type listing struct {
	Symbol    string      `json:"symbol"`
	Currency  string      `json:"currency"` // what a thing kept by this symbol is held in
	Untrusted listingText `json:"untrusted"`
}

type listingText struct {
	Name     string `json:"name"`
	Exchange string `json:"exchange"`
}
