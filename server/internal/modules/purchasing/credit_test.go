package purchasing

import "testing"

func TestCreditExceeded(t *testing.T) {
	cases := []struct {
		name        string
		limit       string
		outstanding string
		amount      string
		want        bool
	}{
		{name: "no limit means unlimited", limit: "0", outstanding: "999", amount: "1", want: false},
		{name: "under limit", limit: "100", outstanding: "40", amount: "50", want: false},
		{name: "exactly at limit", limit: "100", outstanding: "40", amount: "60", want: false},
		{name: "over limit", limit: "100", outstanding: "40", amount: "61", want: true},
		{name: "already over", limit: "100", outstanding: "120", amount: "1", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := creditExceeded(decOf(tc.limit), decOf(tc.outstanding), decOf(tc.amount))
			if got != tc.want {
				t.Fatalf("creditExceeded(%s,%s,%s) = %v, want %v", tc.limit, tc.outstanding, tc.amount, got, tc.want)
			}
		})
	}
}

func TestHighValueRequired(t *testing.T) {
	cases := []struct {
		threshold string
		amount    string
		want      bool
	}{
		{threshold: "0", amount: "999999", want: false},
		{threshold: "10000", amount: "9999.99", want: false},
		{threshold: "10000", amount: "10000", want: true},
		{threshold: "10000", amount: "12000", want: true},
	}
	for _, tc := range cases {
		if got := highValueRequired(decOf(tc.threshold), decOf(tc.amount)); got != tc.want {
			t.Fatalf("highValueRequired(%s,%s) = %v, want %v", tc.threshold, tc.amount, got, tc.want)
		}
	}
}
