package service

import (
	"testing"
	"time"
)

func TestPreviousMonth(t *testing.T) {
	cases := []struct {
		name      string
		now       time.Time
		wantMonth time.Month
		wantYear  int
	}{
		{"january goes to december of last year", time.Date(2027, time.January, 5, 10, 0, 0, 0, time.UTC), time.December, 2026},
		{"january 1st", time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), time.December, 2026},
		{"mid year", time.Date(2026, time.July, 15, 0, 0, 0, 0, time.UTC), time.June, 2026},
		{"march 31 does not overflow into march", time.Date(2026, time.March, 31, 0, 0, 0, 0, time.UTC), time.February, 2026},
		{"may 31 does not overflow into may", time.Date(2026, time.May, 31, 0, 0, 0, 0, time.UTC), time.April, 2026},
		{"december", time.Date(2026, time.December, 12, 0, 0, 0, 0, time.UTC), time.November, 2026},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			month, year := previousMonth(tc.now)
			if month != tc.wantMonth || year != tc.wantYear {
				t.Errorf("previousMonth(%v) = %v %d, want %v %d", tc.now, month, year, tc.wantMonth, tc.wantYear)
			}
		})
	}
}
