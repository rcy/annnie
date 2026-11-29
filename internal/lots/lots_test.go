package lots

import (
	"reflect"
	"testing"
)

func TestAllocate(t *testing.T) {
	open := []Lot{{ID: 1, Shares: 3}, {ID: 2, Shares: 1}, {ID: 3, Shares: 5}}

	for _, tc := range []struct {
		name      string
		shares    float64
		want      []Take
		wantShort float64
	}{
		{"within first lot", 2, []Take{{1, 2}}, 0},
		{"exactly first lot", 3, []Take{{1, 3}}, 0},
		{"spans two lots", 3.5, []Take{{1, 3}, {2, 0.5}}, 0},
		{"spans three lots", 6, []Take{{1, 3}, {2, 1}, {3, 2}}, 0},
		{"everything", 9, []Take{{1, 3}, {2, 1}, {3, 5}}, 0},
		{"too much", 10, []Take{{1, 3}, {2, 1}, {3, 5}}, 1},
		{"dust left in lot is taken", 2.99995, []Take{{1, 3}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, short := Allocate(open, tc.shares)
			if !reflect.DeepEqual(got, tc.want) || short != tc.wantShort {
				t.Errorf("Allocate(%v) = %v, short %v; want %v, short %v", tc.shares, got, short, tc.want, tc.wantShort)
			}
		})
	}
}

func TestAllocateSkipsEmptyLots(t *testing.T) {
	got, short := Allocate([]Lot{{ID: 1, Shares: 0}, {ID: 2, Shares: 2}}, 1)
	if want := []Take{{2, 1}}; !reflect.DeepEqual(got, want) || short != 0 {
		t.Errorf("got %v, short %v; want %v", got, short, want)
	}
}

func TestAmounts(t *testing.T) {
	got := Amounts([]Take{{1, 3}, {2, 1}}, 100)
	if want := []float64{75, 25}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// Parts add up exactly even when they don't divide evenly.
	got = Amounts([]Take{{1, 1}, {2, 1}, {3, 1}}, 100)
	if sum := got[0] + got[1] + got[2]; sum != 100 {
		t.Errorf("parts %v add up to %v, want 100", got, sum)
	}
}
