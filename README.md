# DeckDrop (MVP v0.1)

Web application e motore di alerting per giocatori di **Magic: The Gathering (MTG)**: analisi costi EUR delle decklist (Arena / Moxfield / MTGO), radar giornaliero dei cali di prezzo su Cardmarket (via **Scryfall Bulk Data**) e notifiche istantanee tramite **Bot Telegram**.

---

## Architettura & Librerie Condivise

- **Backend:** Go (`cmd/server`, `cmd/etl`, `internal/domain`, `internal/application`, `internal/adapters`) secondo il pattern Ports & Adapters.
- **Libreria condivisa:** [`github.com/gigliofr/gokit`](https://github.com/gigliofr/gokit) (`envx`, `mongox`, `httpx`, `logx`, `mw`, `notifyx`, `analyticsx`, `privacyx`).
- **Database:** MongoDB (ottimizzato per il piano gratuito **MongoDB Atlas M0 512 MB** tramite chiavi BSON compatte e indice TTL automatico a 90 giorni su `price_history`). In `APP_ENV=development` senza `MONGODB_URI` usa uno store in-memory popolato con dati demo.
- **ETL Giornaliero:** Stream-parser JSON (`encoding/json.Decoder` token-per-token, `< 100 MB` RAM) eseguito alle `04:00 UTC` tramite `robfig/cron/v3`.
- **Frontend:** React 18 + Vite + TypeScript + Tailwind CSS + Recharts (PWA dark-mode).

---

## Avvio Rapido in Sviluppo

```powershell
# 1. Copia la configurazione di esempio
Copy-Item .env.example .env

# 2. Avvia il backend Go (in APP_ENV=development parte subito in-memory con dati demo)
go run ./cmd/server

# 3. In un secondo terminale avvia Vite con proxy verso :8080
cd web
npm install
npm run dev
```

### Esecuzione Manuale ETL Scryfall

```powershell
# Scarica default-cards da Scryfall e aggiorna MongoDB + statistiche 7d/30d/90d
go run ./cmd/etl

# Oppure da file JSON locale
go run ./cmd/etl -file ./sample_cards.json
```

### Catalogo dei precon

`internal/precondata/precons.json` contiene i precon Commander con le liste complete e viene incluso nel binario. Dopo l'uscita di un nuovo set si rigenera con:

```powershell
go run ./cmd/precons
```

Le liste vengono da [taw/magic-preconstructed-decks-data](https://github.com/taw/magic-preconstructed-decks-data), la stessa fonte usata da MTGJSON.

---

## Deploy su Coolify

1. Crea una risorsa **Application** su Coolify collegata al repository GitHub (`Build Pack: Dockerfile`, porta esposta `8080`, healthcheck `GET /healthz`).
2. Imposta le variabili d'ambiente in Coolify (`APP_ENV=production`, `APP_PUBLIC_URL`, `MONGODB_URI`, `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME`, più opzionalmente `OPS_TELEGRAM_*` e `ANALYTICS_*`).

---

## Statistiche e donazioni

- **Visite ed eventi anonimi:** `site-analytics`, attivo con `ANALYTICS_ENDPOINT` e `ANALYTICS_TOKEN`.
- **Utenti che tornano:** per chi collega Telegram si salvano solo prima e ultima visita (90 giorni, collezione `user_activity`). Il lunedì alle 08:00 UTC il riepilogo va nei log e, con `OPS_TELEGRAM_*` impostate, su Telegram.
- **Donazioni:** `DONATION_URL` (https) mostra il link nel footer.

---

## Accesso agli alert

Non ci sono password: `/start` nel bot invia un codice monouso (10 minuti) che collega il browser alla chat con un cookie di sessione `HttpOnly` di 30 giorni. Il chat ID si ricava solo dalla sessione. La chiave dei cookie deriva da `TELEGRAM_BOT_TOKEN`, oppure da `SESSION_SECRET` se impostata. In sviluppo senza bot il codice per la chat demo compare nel log di avvio.

---

## Note Legali

DeckDrop is unofficial Fan Content permitted under the Wizards of the Coast Fan Content Policy. Not approved/endorsed by Wizards. Portions of the materials used are property of Wizards of the Coast. ©Wizards of the Coast LLC. Price data provided by Scryfall.
