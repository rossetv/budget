package model

// AlertKind is one sort of alert, a bit of PushDevice.Kinds when shifted by its number less one.
type AlertKind int

const (
	AlertOnCourse  AlertKind = 1 // the budget is on course
	AlertLateTopUp AlertKind = 2
	AlertRegular   AlertKind = 3 // a regular payment changed
	AlertLimit     AlertKind = 4
	AlertEvening   AlertKind = 5
	AlertPlanLate  AlertKind = 6 // something in the person's own plan is late
)

// Bit is the kind's bit in a kinds mask.
func (k AlertKind) Bit() int { return 1 << (k - 1) }

// AlertName is how the kind is named in the API.
var AlertName = map[AlertKind]string{
	AlertOnCourse:  "on-course",
	AlertLateTopUp: "late-top-up",
	AlertRegular:   "regular-changed",
	AlertLimit:     "limit",
	AlertEvening:   "evening",
	AlertPlanLate:  "plan-late",
}

// DefaultAlertKinds is what a new device gets: kinds 1 to 4.
const DefaultAlertKinds = 1<<0 | 1<<1 | 1<<2 | 1<<3

// PushDevice is a phone or browser a person takes alerts on.
type PushDevice struct {
	ID        int64
	Person    int64
	Endpoint  string
	P256dh    string
	Auth      string
	Kinds     int    // a mask of AlertKind.Bit
	ServerKey string // the public key it subscribed with
	Created   int64  // unix seconds
}

// Has says whether the device takes this kind.
func (d PushDevice) Has(k AlertKind) bool { return d.Kinds&k.Bit() != 0 }
