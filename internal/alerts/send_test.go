package alerts

import (
	"encoding/json"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestThePayloadCarriesTheTopicTheServiceWorkerTagsWith(t *testing.T) {
	h := newHome(t, mask(model.AlertLimit))
	h.f.lim = model.Limits{Rows: []model.LimitRow{limitRow(3, model.LimitCaution)}}
	h.pass(t)
	h.f.lim.Rows = append(h.f.lim.Rows, limitRow(4, model.LimitCaution))
	h.pass(t)
	if h.snd.count() != 1 {
		t.Fatalf("sent %d, want 1", h.snd.count())
	}
	m := h.snd.got[0]
	var p struct{ Topic string }
	if err := json.Unmarshal([]byte(m.body), &p); err != nil {
		t.Fatal(err)
	}
	if p.Topic == "" || p.Topic != m.opts.Topic {
		t.Errorf("payload topic %q, header topic %q", p.Topic, m.opts.Topic)
	}
}
