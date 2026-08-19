package vpn

import "testing"

// bom devolve um servidor que passa por todos os pisos de qualidade.
func bom(host, country string, score int64) Server {
	return Server{
		HostName:     host,
		CountryShort: country,
		CountryLong:  country,
		Score:        score,
		Speed:        50_000_000,
		Uptime:       10 * 60 * 60 * 1000,
		Sessions:     10,
		LogType:      "2weeks",
	}
}

func hosts(servers []Server) []string {
	out := make([]string, len(servers))
	for i, s := range servers {
		out[i] = s.HostName
	}
	return out
}

func TestRankExcluiPaises(t *testing.T) {
	servers := []Server{
		bom("br1", "BR", 9_000_000), // pontuacao mais alta, mas e o Brasil
		bom("jp1", "JP", 100),
	}

	got := Rank(servers, RankOptions{ExcludeCountries: []string{"BR"}, Limit: 5})

	if len(got) != 1 || got[0].HostName != "jp1" {
		t.Fatalf("candidatos = %v, quero apenas jp1", hosts(got))
	}
}

func TestRankExcluiPaisDoUsuario(t *testing.T) {
	// Quem roda de Portugal nao ganha nada conectando em Portugal.
	servers := []Server{bom("pt1", "PT", 9_000_000), bom("jp1", "JP", 1)}

	got := Rank(servers, RankOptions{ExcludeCountries: []string{"BR", "PT"}, Limit: 5})

	if len(got) != 1 || got[0].HostName != "jp1" {
		t.Fatalf("candidatos = %v, quero apenas jp1", hosts(got))
	}
}

func TestRankOrdenaPorScore(t *testing.T) {
	servers := []Server{
		bom("baixo", "JP", 10),
		bom("alto", "JP", 900),
		bom("medio", "JP", 500),
	}

	got := Rank(servers, RankOptions{Limit: 3})

	want := []string{"alto", "medio", "baixo"}
	for i, h := range want {
		if got[i].HostName != h {
			t.Fatalf("ordem = %v, quero %v", hosts(got), want)
		}
	}
}

func TestRankRespeitaLimite(t *testing.T) {
	var servers []Server
	for i := range 20 {
		servers = append(servers, bom(string(rune('a'+i)), "JP", int64(i)))
	}

	if got := Rank(servers, RankOptions{Limit: 5}); len(got) != 5 {
		t.Errorf("candidatos = %d, quero 5", len(got))
	}
}

func TestRankForceCountry(t *testing.T) {
	servers := []Server{bom("jp1", "JP", 900), bom("us1", "US", 10)}

	got := Rank(servers, RankOptions{ForceCountry: "US", Limit: 5})

	if len(got) != 1 || got[0].HostName != "us1" {
		t.Fatalf("candidatos = %v, quero apenas us1", hosts(got))
	}
}

func TestRankForceCountrySemServidores(t *testing.T) {
	servers := []Server{bom("jp1", "JP", 900)}

	if got := Rank(servers, RankOptions{ForceCountry: "AR", Limit: 5}); len(got) != 0 {
		t.Errorf("candidatos = %v, quero lista vazia", hosts(got))
	}
}

func TestRankForceCountryNaoIgnoraExclusao(t *testing.T) {
	// Forcar o proprio pais do usuario nao pode furar o filtro: conectar la
	// nao mudaria o IP de pais e a verificacao falharia de qualquer forma.
	servers := []Server{bom("br1", "BR", 900)}

	got := Rank(servers, RankOptions{ForceCountry: "BR", ExcludeCountries: []string{"BR"}, Limit: 5})

	if len(got) != 0 {
		t.Errorf("candidatos = %v, quero lista vazia", hosts(got))
	}
}

func TestRankPromoveCacheParaOTopo(t *testing.T) {
	servers := []Server{
		bom("melhor", "JP", 900),
		bom("cacheado", "JP", 5),
		bom("outro", "JP", 500),
	}

	got := Rank(servers, RankOptions{PreferHost: "cacheado", Limit: 3})

	if got[0].HostName != "cacheado" {
		t.Fatalf("ordem = %v, quero cacheado primeiro", hosts(got))
	}
	if len(got) != 3 {
		t.Fatalf("candidatos = %d, quero 3", len(got))
	}
	// O promovido nao pode aparecer duas vezes.
	for _, s := range got[1:] {
		if s.HostName == "cacheado" {
			t.Errorf("cacheado duplicado: %v", hosts(got))
		}
	}
}

func TestRankIgnoraCacheDePaisExcluido(t *testing.T) {
	servers := []Server{bom("br1", "BR", 900), bom("jp1", "JP", 10)}

	got := Rank(servers, RankOptions{
		PreferHost:       "br1",
		ExcludeCountries: []string{"BR"},
		Limit:            5,
	})

	if len(got) != 1 || got[0].HostName != "jp1" {
		t.Fatalf("candidatos = %v, quero apenas jp1", hosts(got))
	}
}

func TestRankIgnoraCacheInexistente(t *testing.T) {
	servers := []Server{bom("jp1", "JP", 900)}

	got := Rank(servers, RankOptions{PreferHost: "sumiu-da-lista", Limit: 5})

	if len(got) != 1 || got[0].HostName != "jp1" {
		t.Fatalf("candidatos = %v, quero apenas jp1", hosts(got))
	}
}

func TestRankRelaxaPisosQuandoFaltamCandidatos(t *testing.T) {
	// Todos abaixo dos pisos: tentar um servidor ruim ainda e melhor do que
	// abrir o Discord sem VPN nenhuma.
	ruim := Server{
		HostName: "fraco", CountryShort: "JP", CountryLong: "Japan",
		Score: 10, Speed: 100_000, Uptime: 1000, Sessions: 500,
	}

	got := Rank([]Server{ruim}, RankOptions{Limit: 5})

	if len(got) != 1 || got[0].HostName != "fraco" {
		t.Fatalf("candidatos = %v, quero fraco", hosts(got))
	}
}

func TestRankPrefereBonsAosRuins(t *testing.T) {
	ruim := Server{
		HostName: "fraco", CountryShort: "JP", CountryLong: "Japan",
		Score: 9_000_000, Speed: 100_000, Uptime: 1000, Sessions: 500,
	}

	// Com bons suficientes para o limite, o fraco nem entra, apesar do Score
	// altissimo: os pisos sao aplicados antes da ordenacao.
	servers := []Server{ruim, bom("a", "JP", 3), bom("b", "JP", 2)}

	got := Rank(servers, RankOptions{Limit: 2})

	for _, s := range got {
		if s.HostName == "fraco" {
			t.Errorf("servidor abaixo dos pisos entrou: %v", hosts(got))
		}
	}
}

func TestRankRemoveDuplicatas(t *testing.T) {
	s := bom("jp1", "JP", 100)

	if got := Rank([]Server{s, s, s}, RankOptions{Limit: 5}); len(got) != 1 {
		t.Errorf("candidatos = %v, quero apenas um", hosts(got))
	}
}

func TestRankListaVazia(t *testing.T) {
	if got := Rank(nil, RankOptions{Limit: 5}); got != nil {
		t.Errorf("quero nil, veio %v", hosts(got))
	}
}

func TestLogRank(t *testing.T) {
	if logRank("no") >= logRank("2weeks") {
		t.Error("politica sem logs deveria ser preferida a duas semanas")
	}
	if logRank("2weeks") >= logRank("desconhecido") {
		t.Error("politica conhecida deveria ser preferida a desconhecida")
	}
}

func TestRankPrefereRelaysNucleo(t *testing.T) {
	// Relays de voluntarios costumam apresentar certificado com nome que nao
	// bate com opengw.net, e o cliente SSTP do Windows recusa na hora. Por isso
	// um relay nucleo com Score baixo vale mais do que um voluntario otimo.
	servers := []Server{
		bom("vpn999888777", "JP", 9_000_000),
		bom("public-vpn-251", "JP", 10),
	}

	got := Rank(servers, RankOptions{Limit: 2})

	if got[0].HostName != "public-vpn-251" {
		t.Fatalf("ordem = %v, quero o relay nucleo primeiro", hosts(got))
	}
}

func TestIsCore(t *testing.T) {
	tests := map[string]bool{
		"public-vpn-251": true,
		"public-vpn-1":   true,
		"vpn257712457":   false,
		"":               false,
		"publicvpn-2":    false,
	}
	for host, want := range tests {
		if got := IsCore(Server{HostName: host}); got != want {
			t.Errorf("IsCore(%q) = %v, quero %v", host, got, want)
		}
	}
}
