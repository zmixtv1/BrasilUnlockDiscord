package vpn

import (
	"sort"
	"strings"
)

// Pisos de qualidade. Servidores abaixo disso costumam recusar a conexao ou
// cair no meio do uso, entao gastar 15 segundos tentando neles e desperdicio.
const (
	minSpeedBps = 3_000_000      // 3 Mbps
	minUptimeMs = 30 * 60 * 1000 // 30 minutos no ar
	maxSessions = 120            // relay lotado responde mal
)

// RankOptions controla a selecao de candidatos.
type RankOptions struct {
	// ExcludeCountries lista codigos ISO que nunca devem ser usados. O pais do
	// proprio usuario entra aqui: conectar nele nao mudaria nada.
	ExcludeCountries []string
	// ForceCountry, se preenchido, restringe a selecao a um unico pais.
	ForceCountry string
	// PreferHost e o servidor que funcionou da ultima vez; vai para o topo se
	// ainda estiver na lista e passar pelos filtros de exclusao.
	PreferHost string
	// Limit e quantos candidatos devolver.
	Limit int
}

// Rank filtra e ordena os servidores, devolvendo os melhores candidatos.
//
// Os filtros de exclusao (pais) sao absolutos. Ja os pisos de qualidade sao
// relaxados progressivamente se sobrarem poucos candidatos: e melhor tentar um
// servidor mediano do que devolver lista vazia e abrir o Discord sem VPN.
func Rank(servers []Server, opts RankOptions) []Server {
	if opts.Limit <= 0 {
		opts.Limit = 5
	}

	allowed := filterByCountry(servers, opts)
	if len(allowed) == 0 {
		return nil
	}

	// Tenta com os pisos cheios e vai afrouxando ate ter candidatos suficientes.
	tiers := []func(Server) bool{
		func(s Server) bool {
			return s.Speed >= minSpeedBps && s.Uptime >= minUptimeMs && s.Sessions <= maxSessions
		},
		func(s Server) bool { return s.Speed >= minSpeedBps/3 && s.Uptime >= minUptimeMs/6 },
		func(Server) bool { return true },
	}

	var picked []Server
	for _, keep := range tiers {
		picked = picked[:0]
		for _, s := range allowed {
			if keep(s) {
				picked = append(picked, s)
			}
		}
		if len(picked) >= opts.Limit {
			break
		}
	}

	sortByHealth(picked)
	if len(picked) > opts.Limit {
		picked = picked[:opts.Limit]
	}
	return promote(picked, allowed, opts.PreferHost, opts.Limit)
}

func filterByCountry(servers []Server, opts RankOptions) []Server {
	excluded := make(map[string]bool, len(opts.ExcludeCountries))
	for _, c := range opts.ExcludeCountries {
		if c = strings.ToUpper(strings.TrimSpace(c)); c != "" {
			excluded[c] = true
		}
	}
	force := strings.ToUpper(strings.TrimSpace(opts.ForceCountry))

	seen := make(map[string]bool, len(servers))
	out := make([]Server, 0, len(servers))
	for _, s := range servers {
		if s.HostName == "" || seen[s.HostName] {
			continue
		}
		if excluded[s.CountryShort] {
			continue
		}
		if force != "" && s.CountryShort != force {
			continue
		}
		seen[s.HostName] = true
		out = append(out, s)
	}
	return out
}

// corePrefix identifica os relays mantidos pelo proprio projeto VPN Gate.
const corePrefix = "public-vpn-"

// IsCore informa se o servidor e um relay nucleo do VPN Gate.
//
// A distincao importa muito para SSTP, e foi observada na pratica: os relays
// nucleo apresentam certificado valido para o dominio opengw.net, enquanto boa
// parte dos relays de voluntarios apresenta certificado com outro nome e o
// cliente do Windows recusa a conexao de imediato ("o nome CN do certificado
// nao corresponde"). Por isso a preferencia vem antes ate do Score.
func IsCore(s Server) bool { return strings.HasPrefix(s.HostName, corePrefix) }

// sortByHealth ordena do melhor para o pior. Depois da preferencia por relays
// nucleo, o Score manda, por ser a nota composta que o proprio VPN Gate calcula
// a partir de banda, latencia e estabilidade observadas; o resto so desempata.
func sortByHealth(s []Server) {
	sort.SliceStable(s, func(i, j int) bool {
		a, b := s[i], s[j]
		if ca, cb := IsCore(a), IsCore(b); ca != cb {
			return ca
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Speed != b.Speed {
			return a.Speed > b.Speed
		}
		if a.Sessions != b.Sessions {
			return a.Sessions < b.Sessions
		}
		if la, lb := logRank(a.LogType), logRank(b.LogType); la != lb {
			return la < lb
		}
		return a.HostName < b.HostName
	})
}

// promote coloca o servidor do cache em primeiro lugar, se ele ainda existir e
// for permitido. Reconectar no mesmo relay da vez anterior costuma funcionar de
// primeira e deixa a execucao bem mais rapida.
func promote(picked, allowed []Server, host string, limit int) []Server {
	if host == "" {
		return picked
	}

	var fav Server
	found := false
	for _, s := range allowed {
		if s.HostName == host {
			fav, found = s, true
			break
		}
	}
	if !found {
		return picked
	}

	out := make([]Server, 0, limit)
	out = append(out, fav)
	for _, s := range picked {
		if s.HostName == host {
			continue
		}
		if len(out) == limit {
			break
		}
		out = append(out, s)
	}
	return out
}

// logRank traduz a politica de logs declarada pelo operador voluntario numa
// ordem de preferencia (menor e melhor). E so criterio de desempate: o valor e
// autodeclarado e nao ha como verifica-lo.
func logRank(t string) int {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "no", "none":
		return 0
	case "1day", "2days", "3days":
		return 1
	case "1week", "2weeks":
		return 2
	default:
		return 3
	}
}
