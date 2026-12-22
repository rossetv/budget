package store

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func device(person int64, endpoint string, kinds int) model.PushDevice {
	return model.PushDevice{Person: person, Endpoint: endpoint, P256dh: "key", Auth: "auth", Kinds: kinds, ServerKey: "server"}
}

func TestAnEndpointTakenByAnotherPersonDropsTheOldDeviceAndItsKinds(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	ctx := t.Context()
	must(t, s.SavePushDevice(ctx, device(alex.ID, "https://push.example/a", 1|2|4)))
	must(t, s.SavePushDevice(ctx, device(sam.ID, "https://push.example/a", model.AlertEvening.Bit())))

	old, err := s.PushDevices(ctx, alex.ID)
	must(t, err)
	equal(t, len(old), 0)
	got := get[model.PushDevice](t)(s.PushDeviceByEndpoint(ctx, "https://push.example/a"))
	equal(t, got.Person, sam.ID)
	equal(t, got.Kinds, model.AlertEvening.Bit())
}

func TestSavingTheSameEndpointAgainUpdatesTheDevice(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	ctx := t.Context()
	must(t, s.SavePushDevice(ctx, device(alex.ID, "https://push.example/a", 1)))
	d := device(alex.ID, "https://push.example/a", 3)
	d.ServerKey, d.Auth = "new", "other"
	must(t, s.SavePushDevice(ctx, d))

	devices, err := s.PushDevices(ctx, alex.ID)
	must(t, err)
	equal(t, len(devices), 1)
	equal(t, devices[0].Kinds, 3)
	equal(t, devices[0].ServerKey, "new")
	equal(t, devices[0].Auth, "other")
}

func TestRemovingADeviceNeedsItsOwner(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	ctx := t.Context()
	must(t, s.SavePushDevice(ctx, device(alex.ID, "https://push.example/a", 1)))
	must(t, s.RemovePushDevice(ctx, sam.ID, "https://push.example/a"))
	equal(t, len(get[[]model.PushDevice](t)(s.PushDevices(ctx, alex.ID))), 1)
	must(t, s.RemovePushDevice(ctx, alex.ID, "https://push.example/a"))
	equal(t, len(get[[]model.PushDevice](t)(s.PushDevices(ctx, alex.ID))), 0)
}

func TestDevicesWithKindFiltersByTheMask(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	ctx := t.Context()
	must(t, s.SavePushDevice(ctx, device(alex.ID, "https://push.example/a", model.AlertLimit.Bit())))
	must(t, s.SavePushDevice(ctx, device(sam.ID, "https://push.example/b", model.AlertOnCourse.Bit()|model.AlertLimit.Bit())))
	equal(t, len(get[[]model.PushDevice](t)(s.DevicesWithKind(ctx, model.AlertLimit))), 2)
	got := get[[]model.PushDevice](t)(s.DevicesWithKind(ctx, model.AlertOnCourse))
	equal(t, len(got), 1)
	equal(t, got[0].Person, sam.ID)
}

func TestRemovingAPersonRemovesTheirDevicesAndSentAlerts(t *testing.T) {
	t.Parallel()
	s, _, sam := household(t)
	ctx := t.Context()
	must(t, s.SavePushDevice(ctx, device(sam.ID, "https://push.example/a", 1)))
	must(t, s.MarkAlertSent(ctx, sam.ID, model.AlertLimit, "cat", ""))
	must(t, s.RemovePerson(ctx, sam.ID))
	for _, table := range []string{"push_devices", "sent_alerts"} {
		var n int
		must(t, s.db.QueryRow(`SELECT count(*) FROM `+table).Scan(&n))
		equal(t, n, 0)
	}
}

func TestAnAlertIsMarkedOnceAndPrunedByDay(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	ctx := t.Context()
	has := func(day string) bool {
		return get[bool](t)(s.HasSentAlert(ctx, alex.ID, model.AlertEvening, "s", day))
	}
	equal(t, has("2026-01-01"), false)
	must(t, s.MarkAlertSent(ctx, alex.ID, model.AlertEvening, "s", "2026-01-01"))
	must(t, s.MarkAlertSent(ctx, alex.ID, model.AlertEvening, "s", "2026-01-01"))
	must(t, s.MarkAlertSent(ctx, alex.ID, model.AlertEvening, "s", "2026-02-01"))
	must(t, s.MarkAlertSent(ctx, alex.ID, model.AlertEvening, "s", ""))
	equal(t, has("2026-01-01"), true)

	must(t, s.PruneSentAlerts(ctx, "2026-02-01"))
	equal(t, has("2026-01-01"), false)
	equal(t, has("2026-02-01"), true)
	equal(t, has(""), true)
}

func TestPruneForgetsOnceRowsOfWindowsLongOverAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	ctx := t.Context()
	rows := []struct {
		kind    model.AlertKind
		subject string
		kept    bool
	}{
		{model.AlertLimit, "3|2026-01-01|80", false},
		{model.AlertLimit, "3|2026-01-01|over", false},
		{model.AlertLimit, "3|2026-05-01|80", true},
		{model.AlertLateTopUp, "2026-01-05", false},
		{model.AlertLateTopUp, "2026-05-04", true},
		{model.AlertLateTopUp, "seeded", true},
		{model.AlertLimit, "seeded", true},
		{model.AlertRegular, "stream|up|1200", true},
		{model.AlertRegular, "stream|up|2025-03-01", false},
		{model.AlertRegular, "stream|stopped|2025-12-20", true},
		{model.AlertRegular, "seeded", true},
		{model.AlertPlanLate, "line|2026-03-01", false},
		{model.AlertPlanLate, "line|2026-04-26", true}, // due 14 days before the pruning day
		{model.AlertPlanLate, "seeded", true},
	}
	for _, r := range rows {
		must(t, s.MarkAlertSent(ctx, alex.ID, r.kind, r.subject, ""))
	}
	must(t, s.PruneSentAlerts(ctx, "2026-05-10"))
	for _, r := range rows {
		equal(t, get[bool](t)(s.HasSentAlert(ctx, alex.ID, r.kind, r.subject, "")), r.kept)
	}
}

func TestTheLastZoneIsKeptPerPerson(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	ctx := t.Context()
	zone := func(id int64) string {
		people := get[[]model.Person](t)(s.People(ctx))
		for _, p := range people {
			if p.ID == id {
				return p.LastZone
			}
		}
		return "?"
	}
	equal(t, zone(alex.ID), "")
	must(t, s.SetLastZone(ctx, alex.ID, "Europe/Dublin"))
	must(t, s.SetLastZone(ctx, alex.ID, "Europe/Dublin"))
	equal(t, zone(alex.ID), "Europe/Dublin")
	equal(t, zone(sam.ID), "")
	must(t, s.SetLastZone(ctx, alex.ID, "Asia/Almaty"))
	equal(t, zone(alex.ID), "Asia/Almaty")
}

func TestAKindNoDeviceTakesAnyMoreForgetsWhatWasSeeded(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	ctx := t.Context()
	seeded := func(p model.Person, k model.AlertKind) bool {
		return get[bool](t)(s.HasSentAlert(ctx, p.ID, k, "seeded", ""))
	}
	lim, reg := model.AlertLimit, model.AlertRegular
	a, b := "https://push.example/a", "https://push.example/b"
	must(t, s.SavePushDevice(ctx, device(alex.ID, a, lim.Bit()|reg.Bit())))
	must(t, s.SavePushDevice(ctx, device(alex.ID, b, lim.Bit())))
	must(t, s.SavePushDevice(ctx, device(sam.ID, "https://push.example/c", lim.Bit())))
	for _, p := range []model.Person{alex, sam} {
		must(t, s.MarkAlertSent(ctx, p.ID, lim, "seeded", ""))
		must(t, s.MarkAlertSent(ctx, p.ID, reg, "seeded", ""))
	}

	// Switching a kind off on the one device that took it forgets it; the kind the other device still takes stays.
	must(t, s.SavePushDevice(ctx, device(alex.ID, a, lim.Bit())))
	equal(t, seeded(alex, reg), false)
	equal(t, seeded(alex, lim), true)
	equal(t, seeded(sam, reg), true) // another person's marks are theirs

	// Removing a device forgets what no other device takes; removing the last forgets all.
	must(t, s.RemovePushDevice(ctx, alex.ID, a))
	equal(t, seeded(alex, lim), true)
	must(t, s.RemovePushDevice(ctx, alex.ID, b))
	equal(t, seeded(alex, lim), false)

	// A device taken over by another person leaves its old person with nothing to be seeded for.
	must(t, s.SavePushDevice(ctx, device(sam.ID, "https://push.example/c", reg.Bit())))
	equal(t, seeded(sam, lim), false)
	equal(t, seeded(sam, reg), true)
	must(t, s.SavePushDevice(ctx, device(alex.ID, "https://push.example/c", lim.Bit())))
	equal(t, seeded(sam, reg), false)
}
