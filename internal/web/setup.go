package web

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
)

const (
	codeLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	codeLength  = 8
	// maxWrongCodes locks the code until the app starts again, with the last of them.
	maxWrongCodes = 5
)

// SetupCode makes a new code for claiming the site.
func SetupCode() string {
	code := make([]byte, codeLength)
	for i := range code {
		code[i] = codeLetters[randomBelow(len(codeLetters))]
	}
	return string(code)
}

// randomBelow draws without the bias of a plain remainder.
func randomBelow(n int) int {
	limit := 256 - 256%n
	var b [1]byte
	for {
		_, _ = rand.Read(b[:])
		if int(b[0]) < limit {
			return int(b[0]) % n
		}
	}
}

// plainCode ignores case, spaces and dashes.
func plainCode(code string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(code))
}

// claim counts the wrong codes. It is shared by every request, so that tries at once cannot pass the limit.
type claim struct {
	mu    sync.Mutex
	code  string
	wrong int
}

// try gives nil for the right code while it is not locked.
func (c *claim) try(typed string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	locked := problemOf(http.StatusForbidden, model.ProblemCodeLocked, "")
	if c.wrong >= maxWrongCodes {
		return locked
	}
	typed = plainCode(typed)
	if len(c.code) == codeLength && subtle.ConstantTimeCompare([]byte(typed), []byte(c.code)) == 1 {
		return nil
	}
	if c.wrong++; c.wrong >= maxWrongCodes {
		return locked
	}
	return problemOf(http.StatusForbidden, model.ProblemWrongCode, "")
}

// setup is open to anyone until the site is claimed, and gives nothing away then.
func (s *server) setup(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		c, err := s.caller(r, access.Site)
		switch {
		case err != nil:
			return err
		case c.claimed && !c.known:
			return errStranger
		case c.claimed && !c.Admin:
			return errForbidden
		}
		setup, err := s.view.Setup(r.Context())
		if err != nil {
			return err
		}
		return writeJSON(w, setup)
	}()
	if err != nil {
		s.fail(w, r, err)
	}
}

// claimSite makes whoever gives the code the admin, under the address they signed in with.
func (s *server) claimSite(w http.ResponseWriter, r *http.Request) {
	err := func() error {
		c, err := s.caller(r, access.Site)
		switch {
		case err != nil:
			return err
		case c.claimed && !c.known:
			return errStranger
		case c.claimed:
			return model.ErrClaimed
		}
		var req model.ClaimRequest
		if err := decode(r, &req); err != nil {
			return err
		}
		if err := s.claim.try(req.Code); err != nil {
			return err
		}
		if _, err := s.store.Claim(r.Context(), c.email); err != nil {
			return err
		}
		s.log.Info("the site was claimed by its admin")
		return noContent(w)
	}()
	if err != nil {
		s.fail(w, r, err)
	}
}

func (s *server) setupAdmin(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var req model.AdminRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	name, ok := validName(req.Name)
	if !ok {
		return badField("name")
	}
	if !validTimeZone(req.TimeZone) {
		return badField("timeZone")
	}
	if err := s.store.ChangePerson(r.Context(), me.ID, model.PersonChange{Name: &name}); err != nil {
		return err
	}
	if err := s.store.UpdateInstallation(r.Context(), func(i *model.Installation) { i.TimeZone = req.TimeZone }); err != nil {
		return err
	}
	return noContent(w)
}

// setupDone ends setup for good, once an account counts.
func (s *server) setupDone(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	l, err := s.store.Ledger(r.Context())
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(l.Accounts, func(a model.Account) bool { return a.Counts }) {
		return model.ErrNoneCounts
	}
	if err := s.store.UpdateInstallation(r.Context(), func(i *model.Installation) { i.SetUp = true }); err != nil {
		return err
	}
	return noContent(w)
}
