package model

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStateFilesMatchThePageTypes(t *testing.T) {
	files, err := filepath.Glob("../web/static/states/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no state files: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case name == "banks":
				decode[BankList](t, raw)
			case name == "settings":
				decode[Settings](t, raw)
			case strings.HasPrefix(name, "profile-"):
				decode[Profile](t, raw)
			case strings.HasPrefix(name, "setup-"):
				decode[Setup](t, raw)
			default:
				checkSums(t, decode[WeekPage](t, raw))
			}
		})
	}
}

// decode refuses unknown fields, and finds missing ones by writing the value out again.
func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var v T
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(again, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("the file leaves out a field; in full it is\n%s", again)
	}
	checkValues(t, reflect.ValueOf(v), "")
	return v
}

var known = map[reflect.Type][]string{
	reflect.TypeFor[PageState](): {string(StateNew), string(StateLoading), string(StateLive), string(StateDisconnected)},
	reflect.TypeFor[SetupStep](): {string(SetupClaim), string(SetupAdmin), string(SetupPeople), string(SetupBank), string(SetupAccount), string(SetupDone)},
	reflect.TypeFor[PaceKind]():  {string(PaceSpent), string(PaceNewWeek), string(PaceRunsOut), string(PaceUseExtra), string(PaceLeft)},
	reflect.TypeFor[WayKind]():   {string(WayCard), string(WayDebit), string(WayTransfer), string(WayOther)},
	reflect.TypeFor[LookBack]():  {string(LookBackWeek), string(LookBackMonth), string(LookBackQuarter), string(LookBackYear), string(LookBackEverything)},
}

// checkValues finds null where the page expects a list, and words that are none of the constants.
func checkValues(t *testing.T, v reflect.Value, path string) {
	t.Helper()
	if words, ok := known[v.Type()]; ok && !slices.Contains(words, v.String()) {
		t.Errorf("%s has the unknown value %q", path, v)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			checkValues(t, v.Elem(), path)
		}
	case reflect.Slice:
		if v.IsNil() {
			t.Errorf("%s is null, not an empty list", path)
		}
		for i := range v.Len() {
			checkValues(t, v.Index(i), path)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			checkValues(t, v.Field(i), path+"."+v.Type().Field(i).Name)
		}
	}
}

func checkSums(t *testing.T, p WeekPage) {
	t.Helper()
	w := p.Week
	if w == nil {
		return
	}
	var spent Cents
	for _, d := range w.Days {
		var total Cents
		for i, b := range d.Purchases {
			total += b.Amount
			if i > 0 && b.Time > d.Purchases[i-1].Time {
				t.Errorf("%s is out of order: newest first, then those without a time", b.Name)
			}
			if b.ID == "" && (b.Time != "" || !b.Pending) {
				t.Errorf("%s has no id, so it must be pending and without a time", b.Name)
			}
			if b.Date != d.Date {
				t.Errorf("%s is dated %s under %s", b.Name, b.Date, d.Date)
			}
		}
		if total != d.Total {
			t.Errorf("%s adds up to %d, not %d", d.Date, total, d.Total)
		}
		if d.Date < w.Start || d.Date > w.End {
			t.Errorf("%s is outside the week", d.Date)
		}
		spent += d.Total
	}
	if spent != w.Spent {
		t.Errorf("the days add up to %d, not %d", spent, w.Spent)
	}
	if w.Now != nil && w.Now.BudgetLeft+w.Now.Extra != w.Now.Balance {
		t.Errorf("budget and extra do not add up to the balance")
	}
	if w.LeftOver != nil && (w.TopUp == nil || *w.LeftOver != *w.TopUp-w.Spent) {
		t.Errorf("left over is not the top-up less what was spent")
	}
}
