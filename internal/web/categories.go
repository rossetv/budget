package web

import (
	"net/http"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) addCategory(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var in struct {
		model.CategoryInput
		Income bool `json:"income"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	name, icon, err := model.CheckCategory(in.CategoryInput)
	if err != nil {
		return asProblem(err)
	}
	add := s.store.AddCategory
	if in.Income {
		add = s.store.AddIncomeCategory
	}
	if err := add(r.Context(), name, icon); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) changeCategory(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in model.CategoryInput
	if err := decode(r, &in); err != nil {
		return err
	}
	name, icon, err := model.CheckCategory(in)
	if err != nil {
		return asProblem(err)
	}
	if err := s.store.RenameCategory(r.Context(), id, name, icon); err != nil {
		return err
	}
	return noContent(w)
}

// categoryUses says what removing a category would take with it.
func (s *server) categoryUses(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	uses, err := s.view.CategoryUses(r.Context(), me, id)
	if err != nil {
		return err
	}
	return writeJSON(w, uses)
}

func (s *server) removeCategory(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.RemoveCategory(r.Context(), id); err != nil {
		return err
	}
	return noContent(w)
}

// renameMerchant gives a merchant the name the list shows in its place: 1 to 30 characters, or empty for
// the bank's own. A shop in no row the person may see answers as one that does not exist.
func (s *server) renameMerchant(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in model.MerchantRename
	if err := decode(r, &in); err != nil {
		return err
	}
	merchant := strings.TrimSpace(in.Merchant)
	if merchant == "" {
		return badField("merchant")
	}
	custom := strings.TrimSpace(in.Name)
	if custom != "" {
		var ok bool
		if custom, ok = validName(custom); !ok {
			return badField("name")
		}
	}
	seen, err := s.view.SeesMerchant(r.Context(), me, merchant)
	if err != nil {
		return err
	}
	if !seen {
		return model.ErrNotFound
	}
	var was []string
	if in.Was != nil {
		// Cleaned as the name was before it was stored, or what was typed would read as changed elsewhere.
		was = []string{model.Undirected(*in.Was)}
	}
	if err := s.store.RenameMerchant(r.Context(), merchant, custom, was...); err != nil {
		return err
	}
	return noContent(w)
}

// changePurchaseCategory sets a purchase's category, which its merchant's later purchases take too unless the
// purchase is private.
func (s *server) changePurchaseCategory(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id := s.named(r)
	if id == "" {
		return model.ErrNotFound
	}
	var in model.PurchaseCategoryChange
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := model.CheckPurchaseCategory(in.CategoryID); err != nil {
		return asProblem(err)
	}
	// Seeing the purchase first keeps a person to the days they may see.
	seen, err := s.view.Purchase(r.Context(), me, id)
	if err != nil {
		return err
	}
	if len(seen.Purchases) == 0 {
		return model.ErrNotFound
	}
	// The category shown is worked out by the view, so it is compared here and not where it is written.
	if now := seen.Purchases[0].CategoryID; in.Was != nil && now != *in.Was && now != *in.CategoryID {
		writeJSONStatus(w, http.StatusConflict, model.CategoryChanged{Problem: model.Problem{Code: model.ProblemChanged}, CategoryID: now})
		return nil
	}
	if seen.Purchases[0].Private {
		err = s.store.SetPurchaseCategoryOnly(r.Context(), id, *in.CategoryID, model.SourceHand)
	} else {
		err = s.store.SetPurchaseCategory(r.Context(), id, *in.CategoryID)
	}
	if err != nil {
		return err
	}
	// The purchase as it now stands, so that the sheet can show the category that the change gives it.
	updated, err := s.view.Purchase(r.Context(), me, id)
	if err != nil {
		return err
	}
	if len(updated.Purchases) == 0 {
		return model.ErrNotFound
	}
	return writeJSON(w, updated.Purchases[0])
}

// changeExcluded leaves a purchase out of the figures or counts it again. The matched top-up and a line in
// another currency are not the household's to move.
func (s *server) changeExcluded(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Excluded *bool `json:"excluded"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Excluded == nil {
		return badField("excluded")
	}
	id := s.named(r)
	if id == "" {
		return model.ErrNotFound
	}
	seen, err := s.view.Purchase(r.Context(), me, id)
	if err != nil {
		return err
	}
	if len(seen.Purchases) == 0 {
		return model.ErrNotFound
	}
	if seen.Purchases[0].Private {
		// No purchase has the empty id, so this is the answer to an unknown one.
		_, err := s.view.Purchase(r.Context(), me, "")
		return err
	}
	switch seen.Purchases[0].Locked {
	case model.LockedTopUp:
		http.Error(w, "This sets the budget. Set the budget by hand to exclude it.", http.StatusConflict)
		return nil
	case model.LockedCurrency:
		http.Error(w, "In another currency, so it can't be added to the totals.", http.StatusConflict)
		return nil
	}
	if err := s.store.SetExcluded(r.Context(), id, *in.Excluded); err != nil {
		return err
	}
	return noContent(w)
}
