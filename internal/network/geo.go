package network

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// CountryOf devolve o codigo ISO de duas letras do pais de um IP.
func CountryOf(ctx context.Context, ip string) (string, error) {
	var last error

	// ipapi.co devolve o codigo em texto puro, sem JSON.
	if body, err := get(ctx, "https://ipapi.co/"+ip+"/country/"); err == nil {
		if c, ok := normalizeCountry(body); ok {
			return c, nil
		}
		last = fmt.Errorf("ipapi.co devolveu %q", strings.TrimSpace(body))
	} else {
		last = err
	}

	if body, err := get(ctx, "https://ipwho.is/"+ip); err == nil {
		if c, ok := parseCountryJSON(body, "country_code"); ok {
			return c, nil
		}
		last = fmt.Errorf("ipwho.is devolveu resposta sem country_code")
	} else {
		last = err
	}

	return "", fmt.Errorf("nao foi possivel geolocalizar %s: %w", ip, last)
}

// lookupCombined usa api.myip.com, que devolve IP e pais numa unica chamada.
func lookupCombined(ctx context.Context) (Result, error) {
	body, err := get(ctx, "https://api.myip.com")
	if err != nil {
		return Result{}, err
	}
	var payload struct {
		IP string `json:"ip"`
		CC string `json:"cc"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return Result{}, err
	}
	country, ok := normalizeCountry(payload.CC)
	if payload.IP == "" || !ok {
		return Result{}, fmt.Errorf("api.myip.com devolveu resposta incompleta")
	}
	return Result{IP: payload.IP, Country: country}, nil
}

// parseCountryJSON extrai um campo de codigo de pais de uma resposta JSON.
func parseCountryJSON(body, field string) (string, bool) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return "", false
	}
	s, _ := payload[field].(string)
	return normalizeCountry(s)
}

// normalizeCountry aceita apenas codigos ISO de duas letras. Servicos gratuitos
// devolvem "Undefined", "" ou paginas de erro quando estao com problema, e um
// desses valores passando adiante faria a verificacao de pais dar falso
// positivo.
func normalizeCountry(s string) (string, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) != 2 {
		return "", false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return "", false
		}
	}
	return s, true
}
