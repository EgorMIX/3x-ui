package service

import (
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// Interval plans advance by 24 hours. Calendar plans stay at local midnight,
// even when the first day of a period is the spring clock change.
func TestClientRenewalPreviewMatchesExclusiveExpiry(t *testing.T) {
	for _, zone := range []string{"UTC", "Europe/Helsinki", "Europe/Amsterdam"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Date(2026, time.March, 29, 0, 0, 0, 0, loc) // Sunday
		for _, plan := range []struct {
			name                    string
			days, weekday, monthday int
			first, second           time.Time
		}{
			{"interval", 1, 0, 0, start.Add(24 * time.Hour), start.Add(48 * time.Hour)},
			{"week", 0, 7, 0, start.AddDate(0, 0, 7), start.AddDate(0, 0, 14)},
			{"month", 0, 0, 29, start.AddDate(0, 1, 0), start.AddDate(0, 2, 0)},
		} {
			t.Run(zone+"/"+plan.name, func(t *testing.T) {
				for _, tc := range []struct {
					at              time.Time
					limit, renewals int
					want            time.Time
				}{
					{start.Add(-time.Millisecond), 2, 0, start},
					{start, 2, 1, plan.first},
					{start.Add(time.Millisecond), 2, 1, plan.first},
					{plan.first.Add(-time.Millisecond), 2, 1, plan.first},
					{plan.first, 1, 1, plan.first},
					{plan.first, 2, 2, plan.second},
					{plan.first.Add(time.Millisecond), 2, 2, plan.second},
				} {
					row := xray.ClientTraffic{
						ExpiryTime: start.UnixMilli(), Reset: plan.days, ResetWeekday: plan.weekday,
						ResetDay: plan.monthday, ResetMax: tc.limit,
					}
					expiry, count := catchUpClientRenewal(&row, tc.at.UnixMilli(), loc)
					if expiry != tc.want.UnixMilli() || count != tc.renewals {
						t.Fatalf("at %v, cap %d: expiry %v count %d, want %v/%d", tc.at, tc.limit, time.UnixMilli(expiry), count, tc.want, tc.renewals)
					}
					// Before expiry the preview shows the next renewal, not a charge due now.
					if tc.at.Before(start) {
						continue
					}
					preview, err := previewClientRenewal(ClientRenewalPreviewRequest{
						ExpiryTime: row.ExpiryTime, Reset: row.Reset, ResetWeekday: row.ResetWeekday,
						ResetDay: row.ResetDay, ResetMax: row.ResetMax,
					}, tc.at.UnixMilli(), loc)
					if err != nil || preview.Renewals != count || preview.NextExpiry != tc.want.Format(time.RFC3339Nano) || preview.CanRenew != tc.want.After(tc.at) {
						t.Fatalf("at %v, cap %d: preview=%+v err=%v, want expiry %v count %d", tc.at, tc.limit, preview, err, tc.want, count)
					}
				}
			})
		}
	}
}
