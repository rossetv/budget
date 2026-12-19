package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAPersonFollowsTheirBrowserZoneUntilTheyChooseOne(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.setUp(t)
	page := func(email, browser string) model.PeriodPage {
		t.Helper()
		r := request(t, "GET", "/api/period", email, "")
		if browser != "" {
			r.Header.Set("X-Time-Zone", browser)
		}
		w := s.serve(r)
		if w.Code != http.StatusOK {
			t.Fatalf("the page answered %d %q", w.Code, w.Body.String())
		}
		var p model.PeriodPage
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatalf("the page is %q", w.Body.String())
		}
		return p
	}

	// Noon UTC is already the next day in Auckland.
	got := page(alex, "Pacific/Auckland")
	if got.Today != "2027-03-04" || got.TimeZone != "Pacific/Auckland" {
		t.Errorf("with the browser's zone the page is today %q in %q", got.Today, got.TimeZone)
	}
	// An unknown browser zone falls back to UTC.
	got = page(alex, "Mars/Base")
	if got.Today != "2027-03-03" || got.TimeZone != "UTC" {
		t.Errorf("with no usable browser zone the page is today %q in %q", got.Today, got.TimeZone)
	}

	path := fmt.Sprintf("/api/people/%d", s.alex.ID)
	if w := s.do(t, "PATCH", path, alex, `{"timeZone":"America/New_York"}`); w.Code != http.StatusNoContent {
		t.Fatalf("choosing a zone answered %d %q", w.Code, w.Body.String())
	}
	got = page(alex, "Pacific/Auckland")
	if got.Today != "2027-03-03" || got.TimeZone != "America/New_York" {
		t.Errorf("with a chosen zone the page is today %q in %q", got.Today, got.TimeZone)
	}
	if w := s.do(t, "PATCH", path, alex, `{"timeZone":""}`); w.Code != http.StatusNoContent {
		t.Fatalf("going back to automatic answered %d %q", w.Code, w.Body.String())
	}
	got = page(alex, "Pacific/Auckland")
	if got.Today != "2027-03-04" || got.TimeZone != "Pacific/Auckland" {
		t.Errorf("after going back to automatic the page is today %q in %q", got.Today, got.TimeZone)
	}

	// A member may choose their own zone; another person's is the admin's alone.
	samPath := fmt.Sprintf("/api/people/%d", s.sam.ID)
	if w := s.do(t, "PATCH", samPath, sam, `{"timeZone":"Asia/Tokyo"}`); w.Code != http.StatusNoContent {
		t.Fatalf("Sam's choice of zone answered %d %q", w.Code, w.Body.String())
	}
	got = page(sam, "Pacific/Auckland")
	if got.TimeZone != "Asia/Tokyo" {
		t.Errorf("Sam's page is in %q", got.TimeZone)
	}
	wantProblem(t, s.do(t, "PATCH", path, sam, `{"timeZone":"UTC"}`), http.StatusForbidden, model.ProblemForbidden)
	if w := s.do(t, "PATCH", samPath, alex, `{"timeZone":"UTC"}`); w.Code != http.StatusNoContent {
		t.Errorf("the admin choosing Sam's zone answered %d %q", w.Code, w.Body.String())
	}
}
