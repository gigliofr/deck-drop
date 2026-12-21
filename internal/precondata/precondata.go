// Package precondata contiene il catalogo dei precon Commander con le liste complete.
//
// precons.json è generato da cmd/precons: non va modificato a mano.
// Sta nel binario, quindi non occupa spazio nel database.
package precondata

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/gigliofr/deck-drop/internal/domain"
)

//go:embed precons.json
var raw []byte

// Catalog restituisce tutti i precon, dal più recente.
func Catalog() ([]domain.PreconDeck, error) {
	var out []domain.PreconDeck
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("precondata: %w", err)
	}
	return out, nil
}
