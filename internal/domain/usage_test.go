package domain

import (
	"testing"
	"time"
)

func TestComputeUsage(t *testing.T) {
	now := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	got := ComputeUsage([]UserActivity{
		{"nuovo", ago(2), ago(1)},
		{"tornato", ago(20), ago(3)},
		{"una visita", ago(20), ago(20)},
		{"tornato dopo 6 giorni", ago(16), ago(10)},
		{"perso", ago(80), ago(40)},
	}, []Watchlist{{TelegramChatID: "a"}, {TelegramChatID: "a"}, {TelegramChatID: "b"}}, now)
	want := UsageStats{NewUsers7d: 1, ActiveUsers30d: 4, Returning30d: 1, UsersWithAlerts: 2, ActiveAlerts: 3}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
