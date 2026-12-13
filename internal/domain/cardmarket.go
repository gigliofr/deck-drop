package domain

import (
	"net/url"
	"strings"
)

// CardmarketSearchURL costruisce il link di ricerca Cardmarket per nome.
//
// I link di Scryfall (purchase_uris.cardmarket, formato Products?idProduct=…
// con parametri referrer/utm) dopo la verifica Cloudflare finiscono in errore
// o in home, e con i parametri di tracciamento Cloudflare li blocca del tutto.
// La ricerca per nome porta sempre all'elenco delle stampe della carta.
// Per le carte a due facce si cerca il nome della faccia frontale.
func CardmarketSearchURL(name string) string {
	name = searchName(name)
	if name == "" {
		return ""
	}
	return "https://www.cardmarket.com/en/Magic/Products/Search?searchString=" + url.QueryEscape(name)
}

// CardTraderSearchURL costruisce il link di ricerca CardTrader per nome.
func CardTraderSearchURL(name string) string {
	name = searchName(name)
	if name == "" {
		return ""
	}
	return "https://www.cardtrader.com/en/search?q=" + url.QueryEscape(name)
}

func searchName(name string) string {
	name = strings.TrimSpace(name)
	if front, _, ok := strings.Cut(name, " // "); ok {
		name = strings.TrimSpace(front)
	}
	return name
}
