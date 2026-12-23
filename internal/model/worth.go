package model

import (
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxAssetName is the longest name of a thing kept by hand.
const MaxAssetName = 60

// Why a thing kept by hand has no worth.
const (
	WhyNoPrice    = "no-price"
	WhyNoRate     = "no-rate"
	WhyCurrencies = "currencies" // there is no one currency to give the worth in
	WhyTooLarge   = "too-large"  // the worth, or the total with it, is above MaxFigure
	WhyGone       = "gone"       // the bank no longer gives the account, so it is only named
)

// AssetRow is a thing kept by hand as the page shows it.
type AssetRow struct {
	ID       string    `json:"id"`
	Kind     AssetKind `json:"kind"`
	Name     string    `json:"name"`
	Symbol   string    `json:"symbol"`
	Exchange string    `json:"exchange"`
	Currency string    `json:"currency"`
	Units    Units     `json:"units"` // held, by the typed count and the purchases and sales
	Price    *Micros   `json:"price"` // of one unit, in Currency; null when there is none
	PriceDay Date      `json:"price_day"`
	Typed    bool      `json:"typed"`
	Old      bool      `json:"old"`
	Amount   Cents     `json:"amount"`
	SetOn    Date      `json:"set_on"`
	Worth    *Cents    `json:"worth"`              // in the list's currency
	RateDay  Date      `json:"rate_day,omitempty"` // the day of the rate Worth is at, only when it is old
	Why      *string   `json:"why"`                // why there is no worth, or why it is not in the total
	Mine     bool      `json:"mine"`
	Owner    int64     `json:"owner"`
	Viewers  []int64   `json:"viewers,omitzero"` // only when Mine
	// Growth is how much the dated units of shares have grown, in hundredths of a percent; null when that cannot be
	// said. The outer pointer is set only when Mine, so that nobody else is told of it at all.
	Growth **int64 `json:"growth,omitzero"`
}

// LeftOut names something that is not in a total.
type LeftOut struct {
	ID   string `json:"id"` // of the account or the thing, as two can share a name
	Name string `json:"name"`
	Why  string `json:"why"`
}

// AssetList is what one person may see of the things kept by hand.
type AssetList struct {
	Currency Currency   `json:"currency"`
	Total    Cents      `json:"total"`
	LeftOut  []LeftOut  `json:"left_out"`
	Assets   []AssetRow `json:"assets"`
}

// CheckAsset gives the input with its texts trimmed, or a *FieldError. Whether there is a rate for the
// currency is for the caller to check.
func CheckAsset(in AssetInput) (AssetInput, error) {
	in.Name, in.Symbol, in.Exchange = strings.TrimSpace(in.Name), strings.TrimSpace(in.Symbol), strings.TrimSpace(in.Exchange)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > MaxAssetName {
		return in, bad("name", "must be 1 to 60 characters")
	}
	if len(in.Currency) != 3 || strings.Trim(in.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return in, bad("currency", "must be a currency code")
	}
	if !slices.Contains([]AssetKind{AssetShares, AssetCash, AssetOther}, in.Kind) {
		return in, bad("kind", "must be shares, cash or other")
	}
	if in.Kind != AssetShares {
		if in.Amount < 0 || in.Amount > MaxFigure {
			return in, bad("amount", "must be 0 or more")
		}
		in.Symbol, in.Exchange, in.Counted, in.Price = "", "", 0, 0
		return in, nil
	}
	in.Amount = 0
	if in.Counted < 0 || in.Counted > MaxFigure || in.Counted == 0 && !in.HasMoves {
		return in, bad("units", "must be more than 0")
	}
	if in.Symbol == "" {
		in.Exchange = ""
		if in.Price <= 0 || in.Price > MaxFigure {
			return in, bad("price", "must be more than 0")
		}
		return in, nil
	}
	if len(in.Symbol) > 30 {
		return in, bad("symbol", "is too long")
	}
	if len(in.Exchange) > 100 {
		return in, bad("exchange", "is too long")
	}
	in.Price = 0
	return in, nil
}

// ValueOf is units at price each, in the smallest unit of c, rounded half up; false when it does not fit.
func ValueOf(units Units, price Micros, c Currency) (Cents, bool) {
	// Units are 1e-8 of one and prices 1e-6 of the currency.
	x := new(big.Rat).SetFrac(
		new(big.Int).Mul(new(big.Int).Mul(big.NewInt(int64(units)), big.NewInt(int64(price))), tenTo(c.Decimals)),
		tenTo(14))
	n := new(big.Int).Lsh(x.Num(), 1)
	n.Add(n, x.Denom()).Quo(n, new(big.Int).Lsh(x.Denom(), 1))
	return Cents(n.Int64()), n.IsInt64()
}

func tenTo(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }
