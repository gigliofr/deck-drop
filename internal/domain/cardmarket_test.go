package domain

import "testing"

func TestCardmarketSearchURL(t *testing.T) {
	cases := map[string]string{
		"Command Beacon":                            "https://www.cardmarket.com/en/Magic/Products/Search?searchString=Command+Beacon",
		"Sheoldred, the Apocalypse":                 "https://www.cardmarket.com/en/Magic/Products/Search?searchString=Sheoldred%2C+the+Apocalypse",
		"Delver of Secrets // Insectile Aberration": "https://www.cardmarket.com/en/Magic/Products/Search?searchString=Delver+of+Secrets",
		"Lim-Dûl's Vault":                           "https://www.cardmarket.com/en/Magic/Products/Search?searchString=Lim-D%C3%BBl%27s+Vault",
		"  ":                                        "",
	}
	for in, want := range cases {
		if got := CardmarketSearchURL(in); got != want {
			t.Errorf("CardmarketSearchURL(%q) = %q, atteso %q", in, got, want)
		}
	}
}

func TestCardTraderSearchURL(t *testing.T) {
	if got, want := CardTraderSearchURL("Delver of Secrets // Insectile Aberration"), "https://www.cardtrader.com/en/search?q=Delver+of+Secrets"; got != want {
		t.Errorf("got %q, atteso %q", got, want)
	}
	if got := CardTraderSearchURL(" "); got != "" {
		t.Errorf("nome vuoto: %q", got)
	}
}
