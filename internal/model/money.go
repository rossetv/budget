package model

// Cents is an amount in the smallest unit of its currency: cents for the euro, whole yen for the yen.
type Cents int64

// Currency goes with the amounts it is beside. Its code is empty while no account counts.
type Currency struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"` // how many digits of a Cents come after the point
}

// decimals holds the currencies of ISO 4217 that do not have two.
var decimals = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0, "PYG": 0, "RWF": 0,
	"UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
	"CLF": 4, "UYW": 4,
}

// CurrencyOf takes a currency it does not know to have two decimals, as nearly all have.
func CurrencyOf(code string) Currency {
	n, ok := decimals[code]
	if !ok && code != "" {
		n = 2
	}
	return Currency{Code: code, Decimals: n}
}

// Shown is the currency of an amount as the page shows it. The tenge has two decimals as a bank gives it and
// none as shown, since a cent of it is worth nothing.
func Shown(code string) Currency {
	if code == "KZT" {
		return Currency{Code: code}
	}
	return CurrencyOf(code)
}
