package vpn

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"brasilunlockdiscord/internal/logging"
)

// cacheTTL e por quanto tempo o ultimo servidor bem-sucedido continua sendo
// tentado primeiro. Relays voluntarios mudam de dono e de disponibilidade, por
// isso a memoria e curta.
const cacheTTL = 7 * 24 * time.Hour

// LastGood e o servidor que funcionou na execucao anterior.
type LastGood struct {
	HostName     string    `json:"host_name"`
	CountryShort string    `json:"country_short"`
	SavedAt      time.Time `json:"saved_at"`
}

func cachePath() string { return filepath.Join(logging.Dir(), "last-good.json") }

// LoadLastGood devolve o hostname guardado, se ainda estiver dentro da validade.
// Qualquer problema de leitura resulta em "sem cache" — nunca em erro, porque o
// cache e apenas uma otimizacao.
func LoadLastGood() (LastGood, bool) {
	data, err := os.ReadFile(cachePath())
	if err != nil {
		return LastGood{}, false
	}
	var lg LastGood
	if err := json.Unmarshal(data, &lg); err != nil || lg.HostName == "" {
		return LastGood{}, false
	}
	if time.Since(lg.SavedAt) > cacheTTL {
		return LastGood{}, false
	}
	return lg, true
}

// SaveLastGood registra o servidor que acabou de conectar.
func SaveLastGood(s Server) error {
	data, err := json.Marshal(LastGood{
		HostName:     s.HostName,
		CountryShort: s.CountryShort,
		SavedAt:      time.Now(),
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(logging.Dir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(cachePath(), data, 0o644)
}
