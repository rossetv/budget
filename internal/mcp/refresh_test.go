package mcp

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
)

// askedReader stands in for the reader behind refresh_from_bank. Its other methods are never called.
type askedReader struct {
	Reader
	hold chan struct{} // when set, Refresh waits for it to close
	err  error

	mu    sync.Mutex
	asked []model.Visitor
	ended chan error // when set, gets the context's error once a held Refresh is let go
}

func (r *askedReader) Refresh(ctx context.Context, v model.Visitor) error {
	r.mu.Lock()
	r.asked = append(r.asked, v)
	r.mu.Unlock()
	if r.hold != nil {
		<-r.hold
		r.ended <- ctx.Err()
	}
	return r.err
}

func (r *askedReader) times() []model.Visitor {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked
}

func homeAsking(t *testing.T, r *askedReader) *home {
	t.Helper()
	h := newHome(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(New(h.view, h.find, Changes{Store: h.store, Reader: r, Rates: &wakes{}}, access.New(team, audiences), log))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h
}

func TestEachRefreshAsksTheBankAndAnswersWithTheBudget(t *testing.T) {
	t.Parallel()
	r := &askedReader{}
	h := homeAsking(t, r)
	sam := h.claude("sam@example.com")
	var want, got figures
	call(t, sam, "get_budget", nil, &want)
	for range 2 {
		if said, failed := call(t, sam, "refresh_from_bank", nil, &got); failed {
			t.Fatalf("refused: %s", said)
		}
	}
	if asked := r.times(); len(asked) != 2 || asked[0] != (model.Visitor{}) || asked[1] != (model.Visitor{}) {
		t.Errorf("the bank was asked %d times, as %+v; want twice, with nobody passed on as at the bank", len(asked), asked)
	}
	if got.Freshness.Said != want.Freshness.Said || got.Balance == nil || want.Balance == nil || *got.Balance != *want.Balance {
		t.Errorf("the answer is not the budget: %+v, want %+v", got, want)
	}
}

func TestASlowBankGetsTheBudgetAsItStandsAndIsStillRead(t *testing.T) {
	was := refreshWait
	refreshWait = 50 * time.Millisecond
	t.Cleanup(func() { refreshWait = was })
	r := &askedReader{hold: make(chan struct{}), ended: make(chan error, 1)}
	h := homeAsking(t, r)
	var got figures
	if said, failed := call(t, h.claude("alex@example.com"), "refresh_from_bank", nil, &got); failed || got.Freshness.Said == "" {
		t.Fatalf("no budget while the bank was slow: failed %v, %s", failed, said)
	}
	close(r.hold)
	if err := <-r.ended; err != nil {
		t.Errorf("the read was cut short when the call ended: %v", err)
	}
}

func TestTheAppsOwnFailureToReadIsSaid(t *testing.T) {
	t.Parallel()
	h := homeAsking(t, &askedReader{err: errors.New("the store is gone")})
	var out refusal
	if _, failed := call(t, h.claude("alex@example.com"), "refresh_from_bank", nil, &out); !failed || out.Error.Code != model.ProblemInternal {
		t.Errorf("failed %v with code %q, want the app's own failure", failed, out.Error.Code)
	}
}
