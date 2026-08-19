package vpn

import (
	"strings"
	"testing"
)

func TestRenderEntry(t *testing.T) {
	out := renderEntry("BrasilUnlockDiscord-tmp", "public-vpn-251.opengw.net", "ABCDEF")

	// Chaves sem as quais a conexao nao funciona como o programa precisa.
	obrigatorias := []string{
		"[BrasilUnlockDiscord-tmp]",
		"VpnStrategy=5",        // SSTP, o cliente nativo do Windows
		"IpPrioritizeRemote=1", // rota padrao pelo tunel
		"AuthRestrictions=512", // MS-CHAPv2, aceito pelos relays
		"Type=2",               // conexao VPN
		"PhoneNumber=public-vpn-251.opengw.net",
		"Guid=ABCDEF",
		"Device=WAN Miniport (SSTP)",
		"DEVICE=vpn",
		"MEDIA=rastapi",
	}
	for _, chave := range obrigatorias {
		if !strings.Contains(out, chave) {
			t.Errorf("falta %q na entrada gerada", chave)
		}
	}

	// O arquivo de phonebook do Windows usa CRLF.
	if strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
		t.Error("ha quebras de linha sem CR na entrada gerada")
	}
}

func TestStripSection(t *testing.T) {
	outra := "[MinhaVPN]\r\nType=2\r\nPhoneNumber=exemplo.com\r\n"
	nossa := renderEntry("BrasilUnlockDiscord-tmp", "host.opengw.net", "AAAA")

	tests := []struct {
		name        string
		content     string
		wantHas     []string
		wantMissing []string
	}{
		{
			name:        "remove a nossa preservando a do usuario",
			content:     outra + nossa,
			wantHas:     []string{"[MinhaVPN]", "PhoneNumber=exemplo.com"},
			wantMissing: []string{"[BrasilUnlockDiscord-tmp]", "host.opengw.net", "MEDIA=rastapi"},
		},
		{
			name:        "nossa entrada vindo primeiro",
			content:     nossa + outra,
			wantHas:     []string{"[MinhaVPN]"},
			wantMissing: []string{"[BrasilUnlockDiscord-tmp]", "host.opengw.net"},
		},
		{
			name:        "arquivo so com a nossa entrada",
			content:     nossa,
			wantMissing: []string{"[BrasilUnlockDiscord-tmp]"},
		},
		{
			name:    "arquivo sem a nossa entrada fica intacto",
			content: outra,
			wantHas: []string{"[MinhaVPN]", "PhoneNumber=exemplo.com"},
		},
		{
			name:    "conteudo vazio",
			content: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripSection(tt.content, "BrasilUnlockDiscord-tmp")
			for _, s := range tt.wantHas {
				if !strings.Contains(got, s) {
					t.Errorf("resultado perdeu %q:\n%s", s, got)
				}
			}
			for _, s := range tt.wantMissing {
				if strings.Contains(got, s) {
					t.Errorf("resultado ainda contem %q:\n%s", s, got)
				}
			}
		})
	}
}

// Uma entrada do usuario cujo nome apenas comece igual ao nosso nao pode ser
// removida junto.
func TestStripSectionNaoRemovePrefixoParecido(t *testing.T) {
	content := "[BrasilUnlockDiscord-tmp-do-usuario]\r\nType=2\r\n" + renderEntry("BrasilUnlockDiscord-tmp", "h.opengw.net", "A")

	got := stripSection(content, "BrasilUnlockDiscord-tmp")

	if !strings.Contains(got, "[BrasilUnlockDiscord-tmp-do-usuario]") {
		t.Error("removeu uma entrada de nome apenas parecido")
	}
	if strings.Contains(got, "h.opengw.net") {
		t.Error("nao removeu a nossa entrada")
	}
}

// Escrever a mesma entrada duas vezes nao pode acumular secoes duplicadas.
func TestStripSectionRemoveDuplicatas(t *testing.T) {
	dobrada := renderEntry("BrasilUnlockDiscord-tmp", "a.opengw.net", "A") +
		renderEntry("BrasilUnlockDiscord-tmp", "b.opengw.net", "B")

	got := stripSection(dobrada, "BrasilUnlockDiscord-tmp")

	if strings.TrimSpace(got) != "" {
		t.Errorf("sobrou conteudo:\n%s", got)
	}
}

func TestStripSectionsWithPrefix(t *testing.T) {
	usuario := "[MinhaVPN]\r\nType=2\r\nPhoneNumber=exemplo.com\r\n"
	content := usuario +
		renderEntry("BrasilUnlockDiscord-tmp-1", "a.opengw.net", "A") +
		renderEntry("BrasilUnlockDiscord-tmp-2", "b.opengw.net", "B")

	got, removed := stripSectionsWithPrefix(content, "BrasilUnlockDiscord-tmp")

	if len(removed) != 2 {
		t.Fatalf("removidos = %v, quero as duas tentativas", removed)
	}
	if !strings.Contains(got, "[MinhaVPN]") || !strings.Contains(got, "exemplo.com") {
		t.Errorf("a VPN do usuario foi perdida:\n%s", got)
	}
	for _, s := range []string{"a.opengw.net", "b.opengw.net", "BrasilUnlockDiscord-tmp"} {
		if strings.Contains(got, s) {
			t.Errorf("sobrou %q no resultado", s)
		}
	}
}

func TestStripSectionsWithPrefixSemNossasEntradas(t *testing.T) {
	usuario := "[MinhaVPN]\r\nType=2\r\n"

	got, removed := stripSectionsWithPrefix(usuario, "BrasilUnlockDiscord-tmp")

	if len(removed) != 0 {
		t.Errorf("removidos = %v, quero nenhum", removed)
	}
	if !strings.Contains(got, "[MinhaVPN]") {
		t.Error("a entrada do usuario deveria ter sido preservada")
	}
}
