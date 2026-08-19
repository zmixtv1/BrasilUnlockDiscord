// Package network descobre o IP publico e o pais correspondente.
//
// Todas as consultas usam HTTPS e um cliente com keep-alive desabilitado: sem
// isso, uma conexao TCP aberta antes do tunel VPN seria reaproveitada depois da
// conexao e devolveria o IP antigo, dando falso negativo na verificacao.
package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// RequestTimeout limita cada consulta individual a um servico.
const RequestTimeout = 10 * time.Second

// Result e o par IP publico + codigo ISO de pais com duas letras maiusculas.
type Result struct {
	IP      string
	Country string
}

// ErrUnavailable indica que nenhum dos servicos consultados respondeu.
var ErrUnavailable = errors.New("nenhum servico de IP respondeu")

// Client devolve um cliente HTTP proprio para deteccao de IP.
//
// DisableKeepAlives e obrigatorio aqui (ver comentario do pacote). O timeout
// cobre a requisicao inteira, incluindo DNS e handshake TLS.
func Client() *http.Client {
	return &http.Client{
		Timeout: RequestTimeout,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			Proxy:             http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: -1,
			}).DialContext,
			TLSHandshakeTimeout: 5 * time.Second,
		},
	}
}

// ipProviders devolvem apenas o IP em texto puro.
var ipProviders = []string{
	"https://api.ipify.org",
	"https://ifconfig.me/ip",
	"https://icanhazip.com",
}

// Lookup descobre IP e pais. Tenta primeiro o servico que devolve os dois de
// uma vez; se falhar, cai para a combinacao IP + geolocalizacao separadas.
func Lookup(ctx context.Context) (Result, error) {
	if r, err := lookupCombined(ctx); err == nil {
		return r, nil
	}

	ip, err := PublicIP(ctx)
	if err != nil {
		return Result{}, err
	}
	country, err := CountryOf(ctx, ip)
	if err != nil {
		// O IP sozinho ja e util (serve para detectar que o IP mudou), entao
		// devolvemos o que temos em vez de descartar tudo.
		return Result{IP: ip}, nil
	}
	return Result{IP: ip, Country: country}, nil
}

// PublicIP consulta os servicos de IP em ordem ate um responder.
func PublicIP(ctx context.Context) (string, error) {
	var last error
	for _, url := range ipProviders {
		body, err := get(ctx, url)
		if err != nil {
			last = err
			continue
		}
		ip := strings.TrimSpace(body)
		if net.ParseIP(ip) != nil {
			return ip, nil
		}
		last = fmt.Errorf("%s devolveu resposta invalida", url)
	}
	if last == nil {
		last = ErrUnavailable
	}
	return "", fmt.Errorf("%w: %v", ErrUnavailable, last)
}

func get(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, RequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "BrasilUnlockDiscord/1.0")

	resp, err := Client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	// Limite de leitura: essas respostas sao minusculas; qualquer coisa maior
	// e resposta errada (pagina de erro, captive portal) e nao interessa.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if err != nil {
		return "", err
	}
	return string(body), nil
}
