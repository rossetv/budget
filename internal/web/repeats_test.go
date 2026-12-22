package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestRepeatsAreAnsweredAsAList(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	s.setUp(t)
	w := s.do(t, "GET", "/api/plan/repeats", sam, "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
}
