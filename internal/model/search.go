package model

// PageSize is how many rows a search answers with.
const PageSize = 100

// SearchQuery is a search of the purchases. Empty filters let everything through.
type SearchQuery struct {
	Text       string  // in the name, note, category or amount
	Persons    []int64 // any of
	Categories []int64 // any of
	Min        bool    // only amounts of 20 EUR/USD/GBP or 10000 KZT and up, in the shown currency
	Page       int     // from 0
}

// PersonShare is what one person of the household paid within a search.
type PersonShare struct {
	Person int64 `json:"person"`
	Total  Cents `json:"total"`
	Count  int   `json:"count"`
}

// SearchResult answers GET /api/search.
type SearchResult struct {
	Currency Currency      `json:"currency"`
	Rows     []Purchase    `json:"rows"`    // one page, newest first
	Total    Cents         `json:"total"`   // of every match, not just the page
	Count    int           `json:"count"`   // of every match
	Persons  []PersonShare `json:"persons"` // every person of the household, those with nothing too
	Page     int           `json:"page"`
	More     bool          `json:"more"`
	Older    bool          `json:"older"` // a match, on this page or not, is from before tracking began
}
