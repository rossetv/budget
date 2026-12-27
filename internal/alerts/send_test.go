package alerts

import (
	"encoding/json"
	"log/slog"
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

func TestAnAlertOpensThePageThatShowsWhatItSpeaksOf(t *testing.T) {
	for kind, want := range map[model.AlertKind]string{
		model.AlertOnCourse: "/#/", model.AlertLateTopUp: "/#/", model.AlertEvening: "/#/",
		model.AlertRegular: "/#/regular", model.AlertLimit: "/#/limits", model.AlertPlanLate: "/#/plan",
	} {
		h := newHome(t, mask(kind))
		devices := []model.PushDevice{{Person: h.p.ID, Endpoint: "https://push.example/secret-a", Kinds: mask(kind)}}
		if !deliver(t.Context(), h.st, h.snd, slog.New(slog.DiscardHandler), Alert{Kind: kind}, devices) || h.snd.count() != 1 {
			t.Fatalf("%s: sent %d", model.AlertName[kind], h.snd.count())
		}
		var p struct{ URL string }
		if err := json.Unmarshal([]byte(h.snd.got[0].body), &p); err != nil {
			t.Fatal(err)
		}
		if p.URL != want {
			t.Errorf("%s opens %q, want %q", model.AlertName[kind], p.URL, want)
		}
	}
}
