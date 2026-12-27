package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/push"
)

// Sender sends one message to one device; *push.Sender is one.
type Sender interface {
	Send(ctx context.Context, sub push.Subscription, payload []byte, opts push.Options) error
}

// payload is what the service worker shows.
type payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	// Topic lets the service worker replace an older alert about the same thing, as it cannot read the push header.
	Topic string `json:"topic,omitempty"`
}

// address is the page that shows what the alert speaks of, as the web page writes its addresses (static/address.js).
// Those about the budget as a whole open Home.
func address(k model.AlertKind) string {
	switch k {
	case model.AlertRegular:
		return "/#/regular"
	case model.AlertLimit:
		return "/#/limits"
	case model.AlertPlanLate:
		return "/#/plan"
	default:
		return "/#/"
	}
}

// deliver sends the alert to each device that takes its kind and says whether it is done with: it went to
// at least one, or nowhere it could be retried. A device the push service no longer knows is removed.
// An endpoint is never logged, as it is a secret of the device.
func deliver(ctx context.Context, st model.Store, snd Sender, log *slog.Logger, a Alert, devices []model.PushDevice) bool {
	body, err := json.Marshal(payload{Title: a.Title, Body: a.Body, URL: address(a.Kind), Topic: a.Topic})
	if err != nil {
		log.Error("cannot make an alert", "kind", model.AlertName[a.Kind])
		return true
	}
	sent, failed := false, false
	for _, d := range devices {
		if !d.Has(a.Kind) {
			continue
		}
		err := snd.Send(ctx, push.Subscription{Endpoint: d.Endpoint, P256dh: d.P256dh, Auth: d.Auth}, body,
			push.Options{TTL: a.TTL, Topic: a.Topic, Urgency: push.Normal})
		switch {
		case err == nil:
			sent = true
		case errors.Is(err, push.ErrGone):
			if err := st.RemovePushDevice(ctx, d.Person, d.Endpoint); err != nil && ctx.Err() == nil {
				log.Error("cannot remove a device that is gone", "person", d.Person, "err", err)
			}
		case ctx.Err() != nil:
			return false
		default:
			failed = true
			// The error may quote the endpoint, so only its kind is logged.
			log.Warn("cannot send an alert", "person", d.Person, "kind", model.AlertName[a.Kind])
		}
	}
	return sent || !failed
}
