package view

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"strconv"

	"github.com/rossetv/budget/internal/growth"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
)

var errTooLarge = errors.New("the worth is above what the page can show")

// oldPrice is how many days a looked-up price may be behind today before it is marked as old.
const oldPrice = 5

// everyMove is a day after any move. None is entered for a day to come, and by another person's clock today may
// still be the day before one that was.
const everyMove = model.Date("9999-12-31")

func (v *View) Assets(ctx context.Context, p model.Person) (model.AssetList, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.AssetList{}, err
	}
	stored, err := v.store.Assets(ctx, s.me)
	if err != nil {
		return model.AssetList{}, err
	}
	ledgers, err := v.store.Ledgers(ctx, s.me)
	if err != nil {
		return model.AssetList{}, err
	}
	list, err := s.assetList(ctx, stored, ledgers, s.assetCurrency(stored))
	if err != nil {
		return model.AssetList{}, err
	}
	return list, v.breakGrowth(ctx, s, stored, ledgers, list.Assets)
}

// breakGrowth works the growth of each row out again beside its closes, so that there is none across a jump in the
// price and the row says what the holding's page says. rows are those of stored, in its order.
func (v *View) breakGrowth(ctx context.Context, s *sight, stored []model.Asset, ledgers map[string]model.ShareLedger, rows []model.AssetRow) error {
	for i, a := range stored {
		row := &rows[i]
		if row.Growth == nil || *row.Growth == nil {
			continue
		}
		latest := &growth.Close{Day: row.PriceDay, Price: *row.Price}
		_, closes, err := v.closesOf(ctx, s.me, a, latest)
		if err != nil {
			return err
		}
		f, err := growth.Work(growth.Input{Ledger: ledgers[a.ID], Currency: model.CurrencyOf(a.Currency),
			Closes: closes, Latest: latest, Today: s.money.rules.Today()})
		// The line's sums can be too large where the row's are not: the row then has no growth, as the page has none.
		if err != nil && !errors.Is(err, growth.ErrTooLarge) {
			return err
		}
		*row.Growth = f.Growth
	}
	return nil
}

// closesOf says what is known of a holding's price history, and gives its closes up to the latest price.
func (v *View) closesOf(ctx context.Context, person model.Person, a model.Asset, latest *growth.Close) (string, []growth.Close, error) {
	key, err := v.store.PriceKey(ctx)
	if err != nil {
		return "", nil, err
	}
	other := a.Quote != nil && a.Quote.Currency != "" && prices.Currency(a.Quote.Currency) != a.Currency
	if a.Symbol == "" || other || key.Key == "" {
		return model.HistoryNone, nil, nil
	}
	ready, err := v.store.HasHistory(ctx, person, a.ID)
	if err != nil {
		return "", nil, err
	}
	history := model.HistoryComing
	if ready {
		history = model.HistoryReady
	}
	closes, err := v.store.Closes(ctx, person, a.ID)
	if err != nil {
		return "", nil, err
	}
	// A close newer than the price shown would have the chart disagree with the worth beside it.
	var out []growth.Close
	for _, c := range closes {
		if latest != nil && c.Day <= latest.Day {
			out = append(out, growth.Close(c))
		}
	}
	return history, out, nil
}

// CheckChange is CheckAsset for a thing already kept.
func (v *View) CheckChange(ctx context.Context, p model.Person, id string, in model.AssetInput) (model.AssetInput, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return in, err
	}
	stored, err := v.store.Assets(ctx, s.me)
	if err != nil {
		return in, err
	}
	// Only the owner's: a refusal over the moves would tell anybody else that there are some.
	i := slices.IndexFunc(stored, func(a model.Asset) bool { return a.ID == id && a.Owner == s.me.ID })
	if i < 0 {
		return in, model.ErrNotFound
	}
	ledgers, err := v.store.Ledgers(ctx, s.me)
	if err != nil {
		return in, err
	}
	l := ledgers[id]
	in.HasMoves = len(l.Moves) > 0
	if in.HasMoves {
		if in.Counted != 0 {
			return in, model.ErrUnitsFixed
		}
		in.Counted = l.Counted
	}
	// Shares that came down to nothing stay, so they can still be renamed and priced: CheckAsset is told as much.
	if stored[i].Kind == model.AssetShares && l.Counted == 0 && in.Counted == 0 {
		in.HasMoves = true
	}
	return v.CheckAsset(ctx, p, in)
}

func (v *View) CheckAsset(ctx context.Context, p model.Person, in model.AssetInput) (model.AssetInput, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return in, err
	}
	in, err = model.CheckAsset(in)
	if err != nil {
		return in, err
	}
	in.SetOn = s.money.rules.Today()
	noRate := &model.FieldError{Field: "currency", Message: "has no exchange rate"}
	if s.rates == nil {
		return in, noRate
	}
	_, err = s.rates.Rate(ctx, in.Currency, "KZT", in.SetOn)
	if errors.Is(err, model.ErrNoRate) {
		return in, noRate
	}
	return in, err
}

// assetCurrency is the person's chosen currency, else the shared budget's, else the one all the things share;
// empty when there is none of these.
func (s *sight) assetCurrency(stored []model.Asset) model.Currency {
	if to, ok := s.wanted(); ok {
		return model.Shown(to)
	}
	if own := s.money.rules.Currency(); own.Code != "" {
		return own
	}
	if s.me.Currency != "" {
		return model.Shown(s.me.Currency)
	}
	code := ""
	for _, a := range stored {
		if code != "" && a.Currency != code {
			return model.Currency{}
		}
		code = a.Currency
	}
	return model.CurrencyOf(code)
}

// assetList works out each thing's worth in the currency given.
func (s *sight) assetList(ctx context.Context, stored []model.Asset, ledgers map[string]model.ShareLedger, in model.Currency) (model.AssetList, error) {
	list := model.AssetList{Currency: in, LeftOut: []model.LeftOut{}, Assets: []model.AssetRow{}}
	for _, a := range stored {
		row, err := s.assetRow(ctx, a, ledgers[a.ID], in)
		if err != nil {
			return model.AssetList{}, err
		}
		// Neither is above MaxFigure, so their sum cannot wrap.
		if row.Worth != nil && list.Total+*row.Worth > model.MaxFigure {
			why := model.WhyTooLarge
			row.Why = &why
		}
		if row.Why == nil {
			list.Total += *row.Worth
		} else {
			list.LeftOut = append(list.LeftOut, model.LeftOut{ID: row.ID, Name: row.Name, Why: *row.Why})
		}
		list.Assets = append(list.Assets, row)
	}
	return list, nil
}

func (s *sight) assetRow(ctx context.Context, a model.Asset, l model.ShareLedger, in model.Currency) (model.AssetRow, error) {
	today := s.money.rules.Today()
	row := model.AssetRow{
		ID: a.ID, Kind: a.Kind, Name: a.Name, Symbol: a.Symbol, Exchange: a.Exchange, Currency: a.Currency,
		Amount: a.Amount, SetOn: a.SetOn, Mine: a.Owner == s.me.ID, Owner: a.Owner,
	}
	if row.Mine {
		row.Viewers = append([]int64{}, a.Viewers...)
	}
	without := func(why string) (model.AssetRow, error) {
		row.Why = &why
		return row, nil
	}
	value := a.Amount
	if a.Kind == model.AssetShares {
		dated, undated, err := growth.Held(l, everyMove)
		if err != nil {
			return model.AssetRow{}, err
		}
		row.Units = dated + undated
		if row.Mine {
			row.Growth = new(*int64)
		}
		switch q := a.Quote; {
		case a.Symbol == "":
			price := a.Price
			row.Price, row.PriceDay, row.Typed = &price, a.SetOn, true
		case q != nil && q.Price > 0 && prices.Currency(q.Currency) == a.Currency:
			price := q.Price
			row.Price, row.PriceDay, row.Old = &price, q.Day, q.Day.DaysTo(today) > oldPrice
		}
		if row.Price == nil {
			return without(model.WhyNoPrice)
		}
		if row.Mine && row.PriceDay != "" {
			f, err := growth.Work(growth.Input{Ledger: l, Currency: model.CurrencyOf(a.Currency),
				Latest: &growth.Close{Day: row.PriceDay, Price: *row.Price}, Today: today})
			if err != nil && !errors.Is(err, growth.ErrTooLarge) {
				return model.AssetRow{}, err
			}
			*row.Growth = f.Growth
		}
		var fits bool
		if value, fits = model.ValueOf(row.Units, *row.Price, model.CurrencyOf(a.Currency)); !fits {
			return without(model.WhyTooLarge)
		}
	}
	if in.Code == "" {
		return without(model.WhyCurrencies)
	}
	worth, rateDay, err := s.worthIn(ctx, value, model.CurrencyOf(a.Currency), in, today)
	if errors.Is(err, model.ErrNoRate) {
		return without(model.WhyNoRate)
	}
	if errors.Is(err, errTooLarge) {
		return without(model.WhyTooLarge)
	}
	if err != nil {
		return model.AssetRow{}, err
	}
	row.Worth, row.RateDay = &worth, rateDay
	return row, nil
}

// worthIn translates an amount as the figures are translated; the day is given only when the rate is old.
func (s *sight) worthIn(ctx context.Context, a model.Cents, from, to model.Currency, today model.Date) (model.Cents, model.Date, error) {
	if from == to {
		if a > model.MaxFigure {
			return 0, "", errTooLarge
		}
		return a, "", nil
	}
	c, old, err := s.atRate(ctx, from, to, today)
	if err != nil {
		return 0, "", err
	}
	if new(big.Rat).Mul(new(big.Rat).SetInt64(int64(a)), c.mul).Cmp(new(big.Rat).SetInt64(model.MaxFigure)) > 0 {
		return 0, "", errTooLarge
	}
	return c.cents(a), old, nil
}

// atRate is the translation from one currency to another at today's rate, or ErrNoRate.
func (s *sight) atRate(ctx context.Context, from, to model.Currency, today model.Date) (conv, model.Date, error) {
	rate := model.Rate{Value: 1, Day: today}
	if from.Code != to.Code {
		if s.rates == nil {
			return conv{}, "", model.ErrNoRate
		}
		var err error
		if rate, err = s.rates.Rate(ctx, from.Code, to.Code, today); err != nil {
			return conv{}, "", err
		}
	}
	mul, ok := new(big.Rat).SetString(strconv.FormatFloat(rate.Value, 'f', -1, 64))
	if !ok || mul.Sign() <= 0 {
		return conv{}, "", model.ErrNoRate
	}
	c := conv{mul: mul.Mul(mul, new(big.Rat).SetFrac(pow10(to.Decimals), pow10(from.Decimals))), line: &model.RateLine{From: from, To: to}}
	var old model.Date
	if rate.Day.DaysTo(today) > oldRate {
		old = rate.Day
	}
	return c, old, nil
}
