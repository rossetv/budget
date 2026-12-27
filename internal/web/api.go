package web

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/growth"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// maxJSON is far above anything the page sends.
const maxJSON = 64 << 10

type problem struct {
	status int
	model.Problem
}

func (p *problem) Error() string { return string(p.Code) }

func problemOf(status int, code model.ProblemCode, field string) error {
	return &problem{status: status, Problem: model.Problem{Code: code, Field: field}}
}

func badField(field string) error {
	return problemOf(http.StatusBadRequest, model.ProblemBadRequest, field)
}

var (
	errForbidden  = problemOf(http.StatusForbidden, model.ProblemForbidden, "")
	errTooLarge   = problemOf(http.StatusRequestEntityTooLarge, model.ProblemTooLarge, "")
	errNotPicture = problemOf(http.StatusUnsupportedMediaType, model.ProblemNotPicture, "")
)

// conflicts are the store's refusals, each with its own code.
var conflicts = []struct {
	err  error
	code model.ProblemCode
}{
	{model.ErrClaimed, model.ProblemClaimed},
	{model.ErrAdminFixed, model.ProblemAdminFixed},
	{model.ErrEmailTaken, model.ProblemEmailTaken},
	{model.ErrNoneCounts, model.ProblemNoneCounts},
	{model.ErrCurrencies, model.ProblemCurrencies},
	{model.ErrUnusable, model.ProblemUnusable},
	{model.ErrNotShared, model.ProblemNotShared},
	{model.ErrChanged, model.ProblemChanged},
	{model.ErrOnlyBudget, model.ProblemOnlyBudget},
	{model.ErrNameTaken, model.ProblemNameTaken},
	{model.ErrTokenUsed, model.ProblemUsed},
	{model.ErrTokenVoid, model.ProblemVoid},
	{model.ErrUnitsFixed, model.ProblemUnitsFixed},
	{model.ErrTickerFixed, model.ProblemTickerFixed},
	{model.ErrReceiptsFull, model.ProblemReceiptsFull},
}

// told is the problem that says what an error is, nil for one of the app's own.
func told(err error) *problem {
	var p *problem
	of := func(status int, code model.ProblemCode, field string) *problem {
		return &problem{status: status, Problem: model.Problem{Code: code, Field: field}}
	}
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, new(*model.NotTrackedError)):
		return of(http.StatusNotFound, model.ProblemNotFound, "")
	case errors.Is(err, model.ErrOutOfReach):
		return of(http.StatusForbidden, model.ProblemOutOfReach, "")
	case errors.Is(err, model.ErrFuture):
		return of(http.StatusBadRequest, model.ProblemFuture, "from")
	case errors.Is(err, model.ErrSameDay):
		return of(http.StatusConflict, model.ProblemSameDay, "first")
	case errors.Is(err, model.ErrNotFound):
		return of(http.StatusNotFound, model.ProblemNotFound, "")
	case errors.Is(err, model.ErrNoCategory), errors.Is(err, model.ErrWrongList):
		return of(http.StatusBadRequest, model.ProblemBadRequest, "categoryId")
	}
	for _, c := range conflicts {
		if errors.Is(err, c.err) {
			return of(http.StatusConflict, c.code, "")
		}
	}
	return nil
}

// fail answers an error under /api. Only the app's own errors are logged, by their text, which holds no
// amount, name or entry: those are never put in an error.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var short *growth.ShortSaleError
	var taken *model.CardTakenError
	switch {
	case errors.As(err, &taken):
		writeJSONStatus(w, http.StatusConflict, model.CardTakenProblem{
			Problem: model.Problem{Code: model.ProblemCardTaken}, Holder: taken.Holder, Last4: taken.Last4,
		})
		return
	case errors.As(err, &short):
		writeJSONStatus(w, http.StatusConflict, model.ShortSaleProblem{
			Problem: model.Problem{Code: model.ProblemShortSale},
			Sale:    model.ShortSale{ID: short.Sale.ID, Day: short.Sale.Day, Units: short.Sale.Units},
			Held:    short.Held,
		})
		return
	case errors.Is(err, growth.ErrTooLarge):
		writeProblem(w, http.StatusBadRequest, model.ProblemTooLarge, "")
		return
	case errors.Is(err, errStranger), errors.Is(err, view.ErrNobody):
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if p := told(err); p != nil {
		writeProblem(w, p.status, p.Code, p.Field)
		return
	}
	s.log.Error("request failed", "method", r.Method, "path", loggedPath(r), "err", err)
	writeProblem(w, http.StatusInternalServerError, model.ProblemInternal, "")
}

func writeProblem(w http.ResponseWriter, status int, code model.ProblemCode, field string) {
	writeJSONStatus(w, status, model.Problem{Code: code, Field: field})
}

func writeJSON(w http.ResponseWriter, v any) error {
	writeJSONStatus(w, http.StatusOK, v)
	return nil
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type handler func(w http.ResponseWriter, r *http.Request, me model.Person) error

// person lets in anyone in the app. Until the site has an admin, it answers 409 setup instead.
func (s *server) person(f handler) http.Handler { return s.signedIn(false, f) }

// admin lets in the admin alone. The page hides what members may not do; this refuses it.
func (s *server) admin(f handler) http.Handler { return s.signedIn(true, f) }

func (s *server) signedIn(admin bool, f handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := s.caller(r, access.Site)
		switch {
		case err != nil:
		case !c.claimed:
			err = problemOf(http.StatusConflict, model.ProblemSetup, "")
		case !c.known:
			err = errStranger
		case admin && !c.Admin:
			err = errForbidden
		default:
			s.keepZone(r, c.Person)
			ctx := model.WithTimeZone(r.Context(), model.EffectiveTimeZone(c.TimeZone, r.Context()))
			err = f(w, r.WithContext(ctx), c.Person)
		}
		if err != nil {
			s.fail(w, r, err)
		}
	})
}

// decode reads one JSON value. A JSON content type is required, as no other site's form can send one.
func decode(r *http.Request, v any) error {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		return badField("")
	}
	in := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxJSON))
	in.DisallowUnknownFields()
	if err := in.Decode(v); err != nil {
		return jsonProblem(err)
	}
	if _, err := in.Token(); !errors.Is(err, io.EOF) {
		return jsonProblem(err)
	}
	return nil
}

func jsonProblem(err error) error {
	var tooLarge *http.MaxBytesError
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooLarge):
		return errTooLarge
	case errors.As(err, &wrongType):
		return badField(wrongType.Field)
	}
	return badField("")
}

// pathID reads {id}. One that cannot be an id is nobody's.
func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, model.ErrNotFound
	}
	return id, nil
}
