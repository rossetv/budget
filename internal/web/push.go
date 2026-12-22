package web

import (
	"errors"
	"net/http"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/push"
)

// maxPushField keeps what a browser sends for a device within what any push service gives.
const maxPushField = 2048

type pushIn struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Kinds []int `json:"kinds"`
}

// savePush takes this device for the person, for the kinds they chose. The person is the session's, never the body's.
func (s *server) savePush(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in pushIn
	if err := decode(r, &in); err != nil {
		return err
	}
	if len(in.Endpoint) > maxPushField || push.CheckEndpoint(in.Endpoint) != nil {
		return badField("endpoint")
	}
	if in.Keys.P256dh == "" || len(in.Keys.P256dh) > maxPushField {
		return badField("keys")
	}
	if in.Keys.Auth == "" || len(in.Keys.Auth) > maxPushField {
		return badField("keys")
	}
	mask := 0
	for _, k := range in.Kinds {
		if k < int(model.AlertOnCourse) || k > int(model.AlertPlanLate) {
			return badField("kinds")
		}
		mask |= model.AlertKind(k).Bit()
	}
	if mask == 0 {
		return badField("kinds")
	}
	err := s.store.SavePushDevice(r.Context(), model.PushDevice{
		Person: me.ID, Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth, Kinds: mask, ServerKey: s.pushKey,
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

type pushEndpoint struct {
	Endpoint string `json:"endpoint"`
}

func (s *server) removePush(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in pushEndpoint
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.store.RemovePushDevice(r.Context(), me.ID, in.Endpoint); err != nil {
		return err
	}
	return noContent(w)
}

// checkPush tells the page whether this browser's subscription is still this person's and current. A device
// another person holds is dropped, as the browser is now this person's.
func (s *server) checkPush(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in pushEndpoint
	if err := decode(r, &in); err != nil {
		return err
	}
	out := struct {
		Mine       bool  `json:"mine"`
		Kinds      []int `json:"kinds"`
		KeyMatches bool  `json:"keyMatches"`
	}{Kinds: []int{}}
	d, err := s.store.PushDeviceByEndpoint(r.Context(), in.Endpoint)
	switch {
	case errors.Is(err, model.ErrNotFound):
	case err != nil:
		return err
	case d.Person != me.ID:
		if err := s.store.RemovePushDevice(r.Context(), d.Person, d.Endpoint); err != nil {
			return err
		}
	default:
		out.Mine = true
		out.KeyMatches = d.ServerKey == s.pushKey
		for k := model.AlertOnCourse; k <= model.AlertPlanLate; k++ {
			if d.Has(k) {
				out.Kinds = append(out.Kinds, int(k))
			}
		}
	}
	return writeJSON(w, out)
}

// keepZone remembers the zone the person's device last named, writing only when it changed.
func (s *server) keepZone(r *http.Request, me model.Person) {
	zone := r.Header.Get("X-Time-Zone")
	if zone == me.LastZone || model.ParseTimeZone(zone) == nil {
		return
	}
	if err := s.store.SetLastZone(r.Context(), me.ID, zone); err != nil {
		s.log.Warn("could not keep a time zone", "err", err)
	}
}

// profileWithKey is the profile with the public key a browser subscribes with.
func (s *server) profileWithKey(w http.ResponseWriter, r *http.Request, me model.Person) error {
	p, err := s.view.Profile(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, struct {
		model.Profile
		PushKey string `json:"pushKey"`
	}{p, s.pushKey})
}
