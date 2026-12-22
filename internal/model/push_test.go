package model

import "testing"

func TestDefaultAlertKindsAreTheFirstFour(t *testing.T) {
	t.Parallel()
	d := PushDevice{Kinds: DefaultAlertKinds}
	for k := AlertOnCourse; k <= AlertLimit; k++ {
		if !d.Has(k) {
			t.Errorf("kind %d is off by default", k)
		}
	}
	if d.Has(AlertEvening) {
		t.Error("the evening alert is on by default")
	}
	if d.Has(AlertPlanLate) {
		t.Error("the late plan alert is on by default")
	}
}
