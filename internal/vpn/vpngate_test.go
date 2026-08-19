package vpn

import (
	"errors"
	"strings"
	"testing"
)

// Amostra fiel ao formato real da API, incluindo os marcadores das pontas.
const amostra = `*vpn_servers
#HostName,IP,Score,Ping,Speed,CountryLong,CountryShort,NumVpnSessions,Uptime,TotalUsers,TotalTraffic,LogType,Operator,Message,OpenVPN_ConfigData_Base64
public-vpn-251,219.100.37.246,2861899,24,202724314,Japan,JP,71,462658565,100651,112002688099,2weeks,MS,,IyMjIyM=
vpn615717977,68.8.68.187,3607945,24,341168810,United States,US,27,462658565,100651,112002688099,no,owner,,IyMjIyM=
*
`

func TestParseCSV(t *testing.T) {
	servers, err := ParseCSV(strings.NewReader(amostra))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("servidores = %d, quero 2: %+v", len(servers), servers)
	}

	jp := servers[0]
	if jp.HostName != "public-vpn-251" {
		t.Errorf("HostName = %q", jp.HostName)
	}
	if jp.CountryShort != "JP" || jp.CountryLong != "Japan" {
		t.Errorf("pais = %q/%q", jp.CountryShort, jp.CountryLong)
	}
	if jp.Score != 2861899 || jp.Speed != 202724314 || jp.Sessions != 71 {
		t.Errorf("metricas = score %d, speed %d, sessions %d", jp.Score, jp.Speed, jp.Sessions)
	}
	if jp.LogType != "2weeks" {
		t.Errorf("LogType = %q", jp.LogType)
	}
	if got := jp.SSTPHost(); got != "public-vpn-251.opengw.net" {
		t.Errorf("SSTPHost = %q", got)
	}
}

func TestParseCSVDescartaLinhasRuins(t *testing.T) {
	tests := []struct {
		name  string
		linha string
	}{
		{"poucas colunas", "so-um-campo,1.2.3.4,10"},
		{"pais com tamanho errado", "host-x,1.2.3.4,1,1,9000000,Japan,JPN,1,999999,1,1,no,op,,x"},
		{"pais vazio", "host-y,1.2.3.4,1,1,9000000,Japan,,1,999999,1,1,no,op,,x"},
		{"hostname vazio", ",1.2.3.4,1,1,9000000,Japan,JP,1,999999,1,1,no,op,,x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := strings.Replace(amostra, "*\n", tt.linha+"\n*\n", 1)
			servers, err := ParseCSV(strings.NewReader(input))
			if err != nil {
				t.Fatalf("erro inesperado: %v", err)
			}
			// As duas linhas boas continuam; a ruim foi descartada.
			if len(servers) != 2 {
				t.Errorf("servidores = %d, quero 2: %+v", len(servers), servers)
			}
		})
	}
}

func TestParseCSVCamposNumericosInvalidos(t *testing.T) {
	// Numeros ilegiveis viram zero em vez de derrubar o servidor inteiro: ele
	// continua utilizavel, so vai para o fim da fila na ordenacao.
	linha := "host-z,1.2.3.4,abc,-,xyz,Japan,JP,,,1,1,no,op,,x\n"
	input := strings.Replace(amostra, "*\n", linha+"*\n", 1)

	servers, err := ParseCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	var found bool
	for _, s := range servers {
		if s.HostName == "host-z" {
			found = true
			if s.Score != 0 || s.Speed != 0 {
				t.Errorf("campos invalidos deveriam virar 0, veio %d/%d", s.Score, s.Speed)
			}
		}
	}
	if !found {
		t.Error("host-z deveria ter sido mantido")
	}
}

func TestParseCSVVazio(t *testing.T) {
	for _, input := range []string{"", "*vpn_servers\n*\n", "#HostName,IP\n"} {
		_, err := ParseCSV(strings.NewReader(input))
		if !errors.Is(err, ErrNoServers) {
			t.Errorf("input %q: erro = %v, quero ErrNoServers", input, err)
		}
	}
}
