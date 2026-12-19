package web

import (
	"net/http"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

// categoryInput checks a category as the page gives it: a name of 1 to 30 characters, and a drawing the
// page has.
func categoryInput(in model.CategoryInput) (name string, icon string, err error) {
	name, ok := validName(in.Name)
	if !ok {
		return "", "", badField("name")
	}
	if !model.ValidIcon(in.Icon) {
		return "", "", badField("icon")
	}
	return name, in.Icon, nil
}

func (s *server) addCategory(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var in model.CategoryInput
	if err := decode(r, &in); err != nil {
		return err
	}
	name, icon, err := categoryInput(in)
	if err != nil {
		return err
	}
	if err := s.store.AddCategory(r.Context(), name, icon); err != nil {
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
	name, icon, err := categoryInput(in)
	if err != nil {
		return err
	}
	if err := s.store.RenameCategory(r.Context(), id, name, icon); err != nil {
		return err
	}
	return noContent(w)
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
// the bank's own.
func (s *server) renameMerchant(w http.ResponseWriter, r *http.Request, _ model.Person) error {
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
		if _, ok := validName(custom); !ok {
			return badField("name")
		}
	}
	if err := s.store.RenameMerchant(r.Context(), merchant, custom); err != nil {
		return err
	}
	return noContent(w)
}

// changePurchaseCategory sets a purchase's category, or, with Merchant, makes it the default for every
// purchase from that merchant and drops this purchase's own choice so that it follows the default.
func (s *server) changePurchaseCategory(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id := r.PathValue("id")
	if id == "" {
		return model.ErrNotFound
	}
	var in model.PurchaseCategoryChange
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.CategoryID != nil && *in.CategoryID < 0 {
		return badField("categoryId")
	}
	list, err := s.view.Purchase(r.Context(), me, id)
	if err != nil {
		return err
	}
	if len(list.Purchases) == 0 {
		return model.ErrNotFound
	}
	merchant := list.Purchases[0].Merchant
	switch {
	case !in.Merchant:
		// nil follows the default; a pointer to 0 is uncategorised; any other id chooses it.
		if err := s.store.SetPurchaseCategory(r.Context(), id, in.CategoryID); err != nil {
			return err
		}
	default:
		if merchant == "" {
			return badField("merchant")
		}
		var category *int64
		if in.CategoryID != nil && *in.CategoryID > 0 {
			category = in.CategoryID
		}
		if err := s.store.SetMerchantCategory(r.Context(), merchant, category); err != nil {
			return err
		}
		if category != nil {
			if err := s.store.SetPurchaseCategory(r.Context(), id, nil); err != nil {
				return err
			}
		}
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
