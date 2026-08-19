package network

import "testing"

func TestNormalizeCountry(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"US", "US", true},
		{"jp", "JP", true},
		{" br \n", "BR", true},
		// Servicos gratuitos devolvem esses valores quando estao com problema.
		// Aceitar qualquer um deles faria a verificacao de pais dar falso
		// positivo e o programa abriria o Discord achando que trocou de pais.
		{"Undefined", "", false},
		{"", "", false},
		{"USA", "", false},
		{"U", "", false},
		{"12", "", false},
		{"U5", "", false},
		{"<html>", "", false},
	}

	for _, tt := range tests {
		got, ok := normalizeCountry(tt.input)
		if ok != tt.ok || got != tt.want {
			t.Errorf("normalizeCountry(%q) = %q,%v; quero %q,%v", tt.input, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseCountryJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
		ok   bool
	}{
		{"resposta valida", `{"success":true,"country_code":"JP"}`, "JP", true},
		{"campo ausente", `{"success":false,"message":"limite atingido"}`, "", false},
		{"campo com tipo errado", `{"country_code":123}`, "", false},
		{"json invalido", `nao e json`, "", false},
		{"corpo vazio", ``, "", false},
		{"pagina de erro html", `<html>429</html>`, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseCountryJSON(tt.body, "country_code")
			if ok != tt.ok || got != tt.want {
				t.Errorf("= %q,%v; quero %q,%v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
