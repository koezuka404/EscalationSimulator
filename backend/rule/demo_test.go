package rule

import "testing"

func TestValidateDemo(t *testing.T) {
	if err := ValidateDemo(1, 1, "even"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDemo(50, 10, "incident"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name         string
		count        int
		intervalSec  int
		distribution string
		want         error
	}{
		{name: "件数が0", intervalSec: 1, distribution: "even", want: ErrInvalidDemoCount},
		{name: "件数が51", count: 51, intervalSec: 1, distribution: "even", want: ErrInvalidDemoCount},
		{name: "間隔が0", count: 1, distribution: "even", want: ErrInvalidDemoInterval},
		{name: "間隔が11", count: 1, intervalSec: 11, distribution: "even", want: ErrInvalidDemoInterval},
		{name: "出方が違う", count: 1, intervalSec: 1, distribution: "internal", want: ErrInvalidDemoDistribution},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sameError(t, ValidateDemo(tc.count, tc.intervalSec, tc.distribution), tc.want)
		})
	}
}
