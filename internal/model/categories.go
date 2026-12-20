package model

import (
	"slices"
	"strings"
)

// Category is one spending category. The built-in ones keep their ids for good, so that the merchant
// category codes the bank sends keep naming the same category after a rename.
type Category struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"` // one of CategoryIcons
}

// The ids of the built-in categories, as the first schema version that had them seeded them.
const (
	CategoryGroceries     int64 = 1
	CategoryEatingOut     int64 = 2
	CategoryTransport     int64 = 3
	CategoryShopping      int64 = 4
	CategoryBills         int64 = 5
	CategoryEntertainment int64 = 6
	CategoryHealth        int64 = 7
	CategoryTravel        int64 = 8
	CategoryHome          int64 = 9
	CategoryCash          int64 = 10
	CategoryFees          int64 = 11
	CategoryOther         int64 = 12
)

// DefaultCategories are the categories a new database starts with. A person may rename or remove any of
// them and add others.
var DefaultCategories = []Category{
	{CategoryGroceries, "Groceries", "cart"},
	{CategoryEatingOut, "Eating out", "fork"},
	{CategoryTransport, "Transport", "bus"},
	{CategoryShopping, "Shopping", "bag"},
	{CategoryBills, "Bills & utilities", "bolt"},
	{CategoryEntertainment, "Entertainment", "play"},
	{CategoryHealth, "Health & beauty", "heart"},
	{CategoryTravel, "Travel", "plane"},
	{CategoryHome, "Home", "house"},
	{CategoryCash, "Cash", "cash"},
	{CategoryFees, "Fees & charges", "receipt"},
	{CategoryOther, "Other", "tag"},
}

// CategoryIcons are the drawings a category may choose from; the page has each one.
var CategoryIcons = []string{
	"cart", "fork", "cup", "bus", "car", "bag", "bolt", "play", "heart", "plane", "house",
	"cash", "receipt", "tag", "gift", "paw", "book", "music", "phone", "drop", "star",
}

// ValidIcon says whether a category may use this drawing.
func ValidIcon(icon string) bool { return slices.Contains(CategoryIcons, icon) }

// Merchant is a person's change to everything bought from one merchant: the name shown in place of the
// bank's, and the category every purchase from it takes unless the purchase has one of its own.
type Merchant struct {
	Merchant   string // the key, as MerchantKey gives it
	Custom     string // the name shown; empty for the bank's own
	CategoryID int64  // 0 for none
}

// MerchantKey tells one merchant from the others: names that differ only in case or spacing are one.
func MerchantKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}
