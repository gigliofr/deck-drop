package domain

import "time"

const (
	// UsageRetention: dopo questo periodo senza visite l'attività di un utente si cancella da sola.
	UsageRetention = 90 * 24 * time.Hour
	usageWindow    = 30 * 24 * time.Hour
	usageWeek      = 7 * 24 * time.Hour
)

// UserActivity ricorda solo la prima e l'ultima visita di chi ha collegato Telegram.
type UserActivity struct {
	ChatID    string    `bson:"_id" json:"telegram_chat_id"`
	FirstSeen time.Time `bson:"first_seen" json:"first_seen"`
	LastSeen  time.Time `bson:"last_seen" json:"last_seen"`
}

// UsageStats riassume quanto viene usato DeckDrop, senza dati dei singoli utenti.
type UsageStats struct {
	NewUsers7d      int // collegati per la prima volta negli ultimi 7 giorni
	ActiveUsers30d  int // almeno una visita negli ultimi 30 giorni
	Returning30d    int // attivi negli ultimi 30 giorni e tornati almeno 7 giorni dopo la prima visita
	UsersWithAlerts int
	ActiveAlerts    int
}

// ComputeUsage calcola le statistiche da attività e alert attivi.
func ComputeUsage(activity []UserActivity, alerts []Watchlist, now time.Time) UsageStats {
	st := UsageStats{ActiveAlerts: len(alerts)}
	for _, a := range activity {
		if now.Sub(a.FirstSeen) <= usageWeek {
			st.NewUsers7d++
		}
		if now.Sub(a.LastSeen) <= usageWindow {
			st.ActiveUsers30d++
			if a.LastSeen.Sub(a.FirstSeen) >= usageWeek {
				st.Returning30d++
			}
		}
	}
	chats := map[string]bool{}
	for _, wl := range alerts {
		chats[wl.TelegramChatID] = true
	}
	st.UsersWithAlerts = len(chats)
	return st
}
