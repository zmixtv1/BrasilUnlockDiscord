package vpn

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"brasilunlockdiscord/internal/network"
)

// PhaseTimeout limita a fase de conexao inteira, somando todas as tentativas.
//
// O limite decide se uma nova tentativa comeca; ele nunca interrompe uma
// discagem em andamento (ver o comentario de Dial). Por isso o tempo real pode
// passar um pouco disso, no maximo o que faltar para a ultima discagem
// terminar por conta propria.
const PhaseTimeout = 3 * time.Minute

// ErrAllFailed indica que nenhum candidato conectou de forma util.
var ErrAllFailed = errors.New("nenhum servidor conectou")

// Result descreve a conexao estabelecida.
type Result struct {
	Server  Server
	IP      string
	Country string
}

// Progress e chamada antes de cada tentativa, para a interface refletir o que
// esta acontecendo. Recebe o servidor e a posicao na fila de candidatos.
type Progress func(s Server, attempt, total int)

// Connect percorre os candidatos ate conseguir uma conexao que realmente mude o
// pais do IP publico.
//
// Conectar nao basta: um relay pode aceitar a discagem e mesmo assim nao rotear
// o trafego, ou rotear por um IP do mesmo pais do usuario. Por isso cada
// tentativa so e considerada boa depois da confirmacao pelo IP publico.
func Connect(
	ctx context.Context,
	log *slog.Logger,
	conn *Connection,
	candidates []Server,
	baseline network.Result,
	progress Progress,
) (*Result, error) {
	if len(candidates) == 0 {
		return nil, ErrAllFailed
	}

	ctx, cancel := context.WithTimeout(ctx, PhaseTimeout)
	defer cancel()

	var last error
	for i, s := range candidates {
		if ctx.Err() != nil {
			break
		}
		if progress != nil {
			progress(s, i+1, len(candidates))
		}
		log.Info("Connecting to "+s.CountryLong,
			"host", s.SSTPHost(), "country", s.CountryShort, "score", s.Score)

		if err := conn.Dial(ctx, s, DialTimeout); err != nil {
			log.Warn("Dial failed", "host", s.SSTPHost(), "error", err)
			last = err
			// Duas falhas nao adianta insistir: o phonebook nao estar sendo
			// aceito e o adaptador SSTP estar preso valem para qualquer
			// servidor, entao trocar de candidato so faria o usuario esperar
			// mais para receber o mesmo erro.
			if errors.Is(err, ErrEntryMissing) || errors.Is(err, ErrPortBusy) {
				return nil, err
			}
			conn.Settle(ctx)
			continue
		}

		res, err := verify(ctx, log, baseline)
		if err != nil {
			log.Warn("Connected but verification failed", "host", s.SSTPHost(), "error", err)
			last = err
			conn.Settle(ctx)
			continue
		}

		log.Info("VPN connected", "host", s.SSTPHost(), "ip", res.IP, "country", res.Country)
		if err := SaveLastGood(s); err != nil {
			log.Warn("Could not save last-good cache", "error", err)
		}
		return &Result{Server: s, IP: res.IP, Country: res.Country}, nil
	}

	if last == nil {
		last = ErrAllFailed
	}
	return nil, fmt.Errorf("%w: %v", ErrAllFailed, last)
}

// verify confirma que o trafego passou a sair por outro pais.
func verify(ctx context.Context, log *slog.Logger, baseline network.Result) (network.Result, error) {
	res, err := network.Lookup(ctx)
	if err != nil {
		return res, fmt.Errorf("nao foi possivel confirmar o IP: %w", err)
	}
	log.Info("Public IP detected", "ip", res.IP, "country", res.Country)

	if res.IP == baseline.IP {
		return res, errors.New("o IP publico nao mudou")
	}
	if res.Country == "" {
		return res, errors.New("nao foi possivel determinar o pais do novo IP")
	}
	if baseline.Country != "" && res.Country == baseline.Country {
		return res, fmt.Errorf("o IP mudou mas continua em %s", res.Country)
	}
	return res, nil
}
