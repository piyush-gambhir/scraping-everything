package main

import (
	"math"
	"testing"
)

func TestWordF1(t *testing.T) {
	for _, tc := range []struct {
		got, want string
		f1        float64
	}{
		{"Open daily, 9 to 5", "open DAILY 9 to 5", 1},
		{"", "open", 0},
		{"open open", "open", 2. / 3},
		{"menu open daily", "open daily now", 2. / 3},
	} {
		if f1 := wordF1(tc.got, tc.want); math.Abs(f1-tc.f1) > 1e-9 {
			t.Errorf("%q and %q: got %f, want %f", tc.got, tc.want, f1, tc.f1)
		}
	}
}
