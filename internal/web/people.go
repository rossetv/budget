package web

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rossetv/budget/internal/model"
)

// changePerson lets a member change their own name, currency and time zone and nothing else. What they pay
// with, their address, how far they look back and anyone else's currency or time zone are the admin's to change.
func (s *server) changePerson(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var c model.PersonChange
	if err := decode(r, &c); err != nil {
		return err
	}
	if !me.Admin && (id != me.ID || c.Email != nil || c.LookBack != nil || len(c.Pays) > 0) {
		return errForbidden
	}
	if c.Name != nil {
		name, ok := validName(*c.Name)
		if !ok {
			return badField("name")
		}
		c.Name = &name
	}
	if c.Email != nil {
		email, ok := validEmail(*c.Email)
		if !ok {
			return badField("email")
		}
		c.Email = &email
		if err := s.addressFixed(r, id, email); err != nil {
			return err
		}
	}
	if c.LookBack != nil && !validLookBack(*c.LookBack) {
		return badField("lookBack")
	}
	if c.TimeZone != nil && !validTimeZone(*c.TimeZone) {
		return badField("timeZone")
	}
	wake := false
	if c.Currency != nil {
		if *c.Currency, wake, err = s.ownCurrency(r, *c.Currency); err != nil {
			return err
		}
	}
	for _, way := range c.Pays {
		if !validWay(way.Way) || way.Person <= 0 {
			return badField("pays")
		}
	}
	if err := s.store.ChangePerson(r.Context(), id, c); err != nil {
		return err
	}
	if wake {
		s.rates.Wake()
	}
	return noContent(w)
}

// ownCurrency checks a person's choice. The account's own currency is kept as empty, which is the account's
// currency whatever it becomes. wake says that rates are needed.
func (s *server) ownCurrency(r *http.Request, code string) (string, bool, error) {
	if code == "" {
		return "", false, nil
	}
	l, err := s.store.Ledger(r.Context())
	if err != nil {
		return "", false, err
	}
	own := ""
	for _, a := range l.Accounts {
		if a.Counts {
			own = a.Currency
			break
		}
	}
	switch {
	case code == own:
		return "", false, nil
	case slices.Contains(model.OwnCurrencies, code):
		return code, true, nil
	}
	return "", false, badField("currency")
}

// addressFixed refuses the admin another address here. The store refuses it too.
func (s *server) addressFixed(r *http.Request, id int64, email string) error {
	people, err := s.store.People(r.Context())
	if err != nil {
		return err
	}
	at := slices.IndexFunc(people, func(p model.Person) bool { return p.ID == id })
	if at >= 0 && people[at].Admin && people[at].Email != email {
		return model.ErrAdminFixed
	}
	return nil
}

func (s *server) addPerson(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var n model.NewPerson
	if err := decode(r, &n); err != nil {
		return err
	}
	var ok bool
	if n.Name, ok = validName(n.Name); !ok {
		return badField("name")
	}
	if n.Email, ok = validEmail(n.Email); !ok {
		return badField("email")
	}
	if n.LookBack != "" && !validLookBack(n.LookBack) {
		return badField("lookBack")
	}
	if n.Last4 != "" && !validLast4(n.Last4) {
		return badField("last4")
	}
	if _, err := s.store.AddPerson(r.Context(), n); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) removePerson(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	people, err := s.store.People(r.Context())
	if err != nil {
		return err
	}
	if len(people) > 0 && people[0].ID == id { // the admin comes first
		return model.ErrAdminFixed
	}
	if err := s.store.RemovePerson(r.Context(), id); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) picture(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	jpeg, err := s.store.Picture(r.Context(), id)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(jpeg)
	return nil
}

// savePicture keeps a picture drawn anew from what was sent, never the file itself.
func (s *server) savePicture(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := ownPicture(r, me)
	if err != nil {
		return err
	}
	// Any image type will do here, as the content decides; a form from another site cannot send one.
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(kind, "image/") {
		return errNotPicture
	}
	sent, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPictureBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return errTooLarge
	case err != nil:
		return badField("")
	}
	jpeg, err := redraw(sent)
	if err != nil {
		return err
	}
	if err := s.store.SavePicture(r.Context(), id, jpeg); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) removePicture(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := ownPicture(r, me)
	if err != nil {
		return err
	}
	if err := s.store.SavePicture(r.Context(), id, nil); err != nil {
		return err
	}
	return noContent(w)
}

// ownPicture gives the {id} whose picture me may change: their own, or anyone's for the admin.
func ownPicture(r *http.Request, me model.Person) (int64, error) {
	id, err := pathID(r)
	if err == nil && !me.Admin && id != me.ID {
		err = errForbidden
	}
	return id, err
}

const maxName = 30

// validName gives the name without spaces around it.
func validName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, utf8.ValidString(name) && n >= 1 && n <= maxName && !strings.ContainsFunc(name, unicode.IsControl)
}

// validEmail gives the address in lower case, as the store keeps it.
func validEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	local, domain, ok := strings.Cut(email, "@")
	return email, ok && local != "" && len(email) <= 254 && strings.Contains(strings.Trim(domain, "."), ".") &&
		!strings.ContainsAny(domain, "@") && !strings.ContainsFunc(email, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

func validLookBack(l model.LookBack) bool {
	switch l {
	case model.LookBackPeriod, model.LookBackMonth, model.LookBackQuarter, model.LookBackYear, model.LookBackEverything:
		return true
	}
	return false
}

func validLast4(s string) bool {
	return len(s) == 4 && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

func validWay(w model.Way) bool {
	switch w.Kind {
	case model.WayCard:
		return validLast4(w.Last4)
	case model.WayDebit, model.WayTransfer, model.WayOther:
		return w.Last4 == ""
	}
	return false
}

func validTimeZone(name string) bool {
	return name == "" || model.ParseTimeZone(name) != nil
}
