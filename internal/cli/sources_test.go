package cli

import (
	"testing"
	"time"
)

func TestFormatSyncDuration(t *testing.T) {
	ms := func(n int64) *time.Duration { d := time.Duration(n) * time.Millisecond; return &d }
	for _, tc := range []struct {
		in   *time.Duration
		want string
	}{
		{nil, "-"},
		{ms(0), "0ms"},
		{ms(850), "850ms"},
		{ms(12_340), "12.3s"},
		{ms(59_949), "59.9s"},
		{ms(64_000), "1m04s"},
		{ms(3_725_000), "62m05s"},
	} {
		if got := formatSyncDuration(tc.in); got != tc.want {
			t.Errorf("formatSyncDuration(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
