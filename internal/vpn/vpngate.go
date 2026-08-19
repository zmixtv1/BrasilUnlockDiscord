// Package vpn conecta a um relay publico do VPN Gate usando o cliente SSTP
// nativo do Windows.
//
// O VPN Gate (Universidade de Tsukuba) publica uma lista aberta de servidores
// voluntarios. Nao existe cadastro: usuario e senha sao as constantes publicas
// documentadas "vpn"/"vpn", iguais para todo mundo, e por isso nao ha nenhuma
// credencial de ninguem envolvida neste programa.
package vpn

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// apiURL e a lista publica de servidores, em CSV.
const apiURL = "https://www.vpngate.net/api/iphone/"

// maxBody limita o download da lista. Ela costuma ter poucos MB; o teto existe
// para o programa nao consumir memoria sem limite se a resposta vier errada.
const maxBody = 32 << 20

// FetchTimeout cobre uma tentativa de download da lista.
const FetchTimeout = 30 * time.Second

// ErrNoServers indica que a lista veio vazia ou ilegivel.
var ErrNoServers = errors.New("nenhum servidor encontrado na lista do VPN Gate")

// Server e uma linha da lista do VPN Gate.
type Server struct {
	HostName     string
	IP           string
	CountryShort string // codigo ISO de duas letras, ex.: "JP"
	CountryLong  string // nome por extenso, ex.: "Japan"
	LogType      string
	Score        int64 // nota composta de saude calculada pelo proprio VPN Gate
	Ping         int64 // ms, medido a partir do VPN Gate (nao do usuario)
	Speed        int64 // bits por segundo
	Sessions     int64 // conexoes ativas no momento
	Uptime       int64 // ms desde que o relay subiu
}

// SSTPHost devolve o hostname DDNS a usar na conexao.
//
// O VPN Gate exige o nome "<host>.opengw.net"; conectar pelo IP direto nao
// funciona, porque o certificado TLS do relay e emitido para o dominio.
func (s Server) SSTPHost() string { return s.HostName + ".opengw.net" }

// FetchServers baixa e interpreta a lista publica de servidores.
func FetchServers(ctx context.Context) ([]Server, error) {
	var last error
	for attempt := 1; attempt <= 2; attempt++ {
		servers, err := fetchOnce(ctx)
		if err == nil {
			return servers, nil
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("falha ao obter a lista do VPN Gate: %w", last)
}

func fetchOnce(ctx context.Context) ([]Server, error) {
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "BrasilUnlockDiscord/1.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d ao buscar a lista", resp.StatusCode)
	}
	return ParseCSV(io.LimitReader(resp.Body, maxBody))
}

// ParseCSV interpreta o corpo da API do VPN Gate.
//
// O formato tem marcadores "*vpn_servers" e "*" nas pontas, um cabecalho
// iniciado por "#" e uma linha por servidor. Linhas defeituosas sao ignoradas
// silenciosamente: a lista e mantida por voluntarios e uma linha ruim nao pode
// derrubar as outras trezentas.
func ParseCSV(r io.Reader) ([]Server, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1 // linhas com contagem de campos irregular sao comuns
	cr.LazyQuotes = true
	cr.ReuseRecord = true

	var servers []Server
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// Erro de sintaxe numa linha: pula e continua lendo as seguintes.
			if errors.Is(err, csv.ErrFieldCount) {
				continue
			}
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				continue
			}
			return nil, err
		}
		if s, ok := parseRecord(rec); ok {
			servers = append(servers, s)
		}
	}

	if len(servers) == 0 {
		return nil, ErrNoServers
	}
	return servers, nil
}

// Indices das colunas do CSV:
// #HostName,IP,Score,Ping,Speed,CountryLong,CountryShort,NumVpnSessions,
// Uptime,TotalUsers,TotalTraffic,LogType,Operator,Message,OpenVPN_ConfigData_Base64
const (
	colHostName     = 0
	colIP           = 1
	colScore        = 2
	colPing         = 3
	colSpeed        = 4
	colCountryLong  = 5
	colCountryShort = 6
	colSessions     = 7
	colUptime       = 8
	colLogType      = 11
	minColumns      = 12
)

func parseRecord(rec []string) (Server, bool) {
	if len(rec) < minColumns {
		return Server{}, false
	}
	host := strings.TrimSpace(rec[colHostName])
	// Descarta cabecalho ("#HostName") e os marcadores ("*vpn_servers", "*").
	if host == "" || strings.HasPrefix(host, "#") || strings.HasPrefix(host, "*") {
		return Server{}, false
	}
	country := strings.ToUpper(strings.TrimSpace(rec[colCountryShort]))
	if len(country) != 2 {
		return Server{}, false
	}

	return Server{
		HostName:     host,
		IP:           strings.TrimSpace(rec[colIP]),
		CountryShort: country,
		CountryLong:  strings.TrimSpace(rec[colCountryLong]),
		LogType:      strings.TrimSpace(rec[colLogType]),
		Score:        atoi(rec[colScore]),
		Ping:         atoi(rec[colPing]),
		Speed:        atoi(rec[colSpeed]),
		Sessions:     atoi(rec[colSessions]),
		Uptime:       atoi(rec[colUptime]),
	}, true
}

// atoi devolve 0 para campos vazios ou invalidos, tratando-os como "pior valor
// possivel" em vez de descartar o servidor inteiro.
func atoi(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
