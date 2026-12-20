package store

import (
	"reflect"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// held is a hold with something to give, of a merchant; booking is an entry of a merchant, a day later and
// with other text.
func held(id int64, reference, merchant string, amount model.Cents) claim {
	return claim{id: id, things: true, purchase: purchase{
		reference: reference, merchant: merchant, content: merchant + " pending", currency: "EUR", amount: amount, day: "2026-03-01",
	}}
}

func booking(key, reference, merchant string, amount model.Cents) target {
	return target{key: key, purchase: purchase{
		reference: reference, merchant: merchant, content: merchant + " booked", currency: "EUR", amount: amount, day: "2026-03-02",
	}}
}

// shown is a hold with nothing of its own that showed its merchant's category.
func shown(c claim) claim {
	c.things, c.shows = false, true
	return c
}

func refund(t target) target {
	t.credit = true
	return t
}

func TestPlacePairsAClaimWithItsBooking(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		claims  []claim
		targets []target
		want    []pair
	}{
		{
			name:    "the same reference at sixty times the amount and another name",
			claims:  []claim{held(1, "r1", "harbour grill", 100)},
			targets: []target{booking("t", "r1", "hrbr grl", 6000)},
			want:    []pair{{1, "t"}},
		},
		{
			name:    "two tipped holds at one merchant without references",
			claims:  []claim{held(1, "", "harbour grill", 1000), held(2, "", "harbour grill", 1200)},
			targets: []target{booking("a", "", "harbour grill", 1200), booking("b", "", "harbour grill", 1400)},
			want:    []pair{{1, "a"}, {2, "b"}},
		},
		{
			name:    "two tipped holds at one merchant with references",
			claims:  []claim{held(1, "x", "harbour grill", 1000), held(2, "y", "harbour grill", 1200)},
			targets: []target{booking("a", "x", "harbour grill", 1200), booking("b", "y", "harbour grill", 1400)},
			want:    []pair{{1, "a"}, {2, "b"}},
		},
		{
			name:    "a reference on two targets",
			claims:  []claim{held(1, "r1", "harbour grill", 1000)},
			targets: []target{booking("a", "r1", "corner bakery", 5000), booking("b", "r1", "corner bakery", 5000)},
		},
		{
			name: "a hold with nothing takes its own booking from a parked claim that is near",
			claims: []claim{
				held(1, "", "harbour grill", 2000),
				{id: 2, purchase: held(2, "q", "harbour grill", 2000).purchase},
			},
			targets: []target{booking("t", "q", "harbour grill", 2100)},
			want:    []pair{{2, "t"}},
		},
		{
			name:    "the same reference on money coming in",
			claims:  []claim{held(1, "r1", "harbour grill", 2000)},
			targets: []target{refund(booking("t", "r1", "harbour grill", 2000))},
		},
		{
			name:    "a hold that showed its merchant's category, by amount under another name",
			claims:  []claim{shown(held(1, "", "harbour grill", 1850))},
			targets: []target{booking("t", "", "hrbr grl", 1850)},
			want:    []pair{{1, "t"}},
		},
		{
			name:    "a hold that showed its merchant's category, near in amount at that merchant",
			claims:  []claim{shown(held(1, "", "harbour grill", 1850))},
			targets: []target{booking("t", "", "harbour grill", 1900)},
			want:    []pair{{1, "t"}},
		},
		{
			name:    "a hold with something to give takes a near booking first from one that only showed a category",
			claims:  []claim{shown(held(1, "", "harbour grill", 1850)), held(2, "", "harbour grill", 1800)},
			targets: []target{booking("t", "", "harbour grill", 1860)},
			want:    []pair{{2, "t"}},
		},
		{
			name:    "a tipped hold with something to give and one that only showed a category, at one merchant",
			claims:  []claim{held(1, "", "harbour grill", 2000), shown(held(2, "", "harbour grill", 2100))},
			targets: []target{booking("a", "", "harbour grill", 2300), booking("b", "", "harbour grill", 2150)},
			want:    []pair{{1, "a"}, {2, "b"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := place(c.claims, c.targets); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("pairs are %v, want %v", got, c.want)
			}
		})
	}
}

func permutations[T any](items []T) [][]T {
	if len(items) <= 1 {
		return [][]T{append([]T(nil), items...)}
	}
	var out [][]T
	for i := range items {
		rest := append(append([]T(nil), items[:i]...), items[i+1:]...)
		for _, p := range permutations(rest) {
			out = append(out, append([]T{items[i]}, p...))
		}
	}
	return out
}

func TestPlaceGivesTheSamePairsInAnyOrderAndUsesNothingTwice(t *testing.T) {
	t.Parallel()
	blind := held(3, "", "pending card", 1850)
	blind.content = "same"
	claims := []claim{
		held(1, "", "harbour grill", 1000),
		held(2, "", "harbour grill", 1200),
		blind,
		held(4, "d", "corner bakery", 300),
	}
	exact, twin := booking("c", "", "corner bakery", 1850), booking("f", "", "corner bakery", 1850)
	exact.content, twin.content = "same", "same"
	targets := []target{
		booking("a", "", "harbour grill", 1200),
		booking("b", "", "harbour grill", 1400),
		exact,
		twin,
		booking("d", "d", "corner bakery", 900),
		booking("e", "", "harbour grill", 1150),
	}
	want := []pair{{1, "e"}, {2, "a"}, {3, "c"}, {4, "d"}}
	for _, cs := range permutations(claims) {
		for _, ts := range permutations(targets) {
			got := place(cs, ts)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("pairs are %v, want %v", got, want)
			}
		}
	}
}
