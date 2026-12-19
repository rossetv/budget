package model

import (
	"slices"
	"strconv"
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

// DefaultCategoryFor gives the built-in category a bank's ISO 18245 merchant category code stands for, or
// 0 when the code says nothing the app can map. It names a built-in id, so a renamed category is still
// found and a removed one is no category at all.
func DefaultCategoryFor(code string) int64 {
	code = strings.TrimSpace(code)
	if len(code) != 4 {
		return 0
	}
	n, err := strconv.Atoi(code)
	if err != nil || n < 1000 {
		return 0
	}
	switch {
	case slices.Contains([]int{6010, 6011, 6012}, n):
		return CategoryCash
	case slices.Contains([]int{5411, 5412, 5422, 5441, 5451, 5462, 5499, 5300, 5921}, n):
		return CategoryGroceries
	case slices.Contains([]int{5811, 5812, 5813, 5814}, n):
		return CategoryEatingOut
	case slices.Contains([]int{5912, 7230, 7297, 7298, 7991}, n) || n >= 8011 && n <= 8099:
		return CategoryHealth
	case slices.Contains([]int{4011, 4111, 4112, 4121, 4131, 4214, 4215, 4784, 4789, 5541, 5542, 7512, 7513, 7519, 7523}, n) ||
		n >= 7531 && n <= 7539:
		return CategoryTransport
	case slices.Contains([]int{4411, 4511, 4582, 4722, 7011, 7012, 7032, 7033}, n):
		return CategoryTravel
	case slices.Contains([]int{4812, 4814, 4816, 4899, 4900, 9311, 9399}, n):
		return CategoryBills
	case n >= 7832 && n <= 7841 || n >= 7911 && n <= 7999:
		return CategoryEntertainment
	case slices.Contains([]int{5200, 5211, 5231, 5251, 5261, 5712, 5713, 5714, 5719, 5722}, n):
		return CategoryHome
	case n >= 5000 && n <= 5999:
		return CategoryShopping
	}
	return 0
}
