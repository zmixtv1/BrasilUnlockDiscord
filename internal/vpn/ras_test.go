package vpn

import (
	"errors"
	"strings"
	"testing"
)

func TestClassifyDialError(t *testing.T) {
	tests := []struct {
		name string
		code int
		// sentinel indica o erro que deve ser reconhecivel com errors.Is.
		sentinel error
	}{
		{
			// 633 e 756 aparecem quando o adaptador SSTP do Windows esta preso.
			// Tentar outro servidor nao ajuda: e preciso parar e avisar.
			name: "porta ocupada", code: 633, sentinel: ErrPortBusy,
		},
		{
			name: "ja discando", code: 756, sentinel: ErrPortBusy,
		},
		{
			// Sem a entrada no phonebook nenhum servidor vai funcionar.
			name: "entrada ausente", code: 623, sentinel: ErrEntryMissing,
		},
		{
			// Certificado do relay com nome errado: problema daquele servidor
			// especifico, entao o proximo candidato deve ser tentado.
			name: "certificado invalido", code: 2148204815,
		},
		{
			name: "servidor nao respondeu", code: 2147952460,
		},
		{
			name: "autenticacao recusada", code: 691,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := classifyDialError(tt.code, "exemplo.opengw.net", "saida do rasdial")
			if err == nil {
				t.Fatal("quero um erro")
			}

			if tt.sentinel != nil {
				if !errors.Is(err, tt.sentinel) {
					t.Fatalf("erro = %v, quero que corresponda a %v", err, tt.sentinel)
				}
				return
			}

			// Falhas comuns nao podem virar ErrPortBusy, senao o programa
			// desistiria de tentar os outros servidores sem motivo.
			if errors.Is(err, ErrPortBusy) || errors.Is(err, ErrEntryMissing) {
				t.Fatalf("erro %v nao deveria abortar a fase de conexao", err)
			}
			if !strings.Contains(err.Error(), "exemplo.opengw.net") {
				t.Errorf("a mensagem deveria citar o servidor: %v", err)
			}
		})
	}
}

func TestFirstLine(t *testing.T) {
	tests := map[string]string{
		"uma linha\r\nsegunda linha": "uma linha",
		"\r\n  com espacos  \r\nx":   "com espacos",
		"sem quebra":                 "sem quebra",
		"":                           "",
	}
	for input, want := range tests {
		if got := firstLine(input); got != want {
			t.Errorf("firstLine(%q) = %q, quero %q", input, got, want)
		}
	}
}

func TestRandomGUIDFormato(t *testing.T) {
	a, err := randomGUID()
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 32 {
		t.Errorf("tamanho = %d, quero 32 caracteres hexadecimais", len(a))
	}
	if a != strings.ToUpper(a) {
		t.Errorf("quero maiusculas, veio %q", a)
	}

	b, err := randomGUID()
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Error("dois identificadores seguidos vieram iguais")
	}
}

// Cada tentativa precisa de um nome proprio: reaproveitar o nome faz uma
// discagem presa contaminar as seguintes com o erro RAS 756.
func TestDialUsaNomeNovoACadaTentativa(t *testing.T) {
	c := New()
	seen := map[string]bool{}

	for range 3 {
		c.attempt++
		name := entryNameFor(c.attempt)
		if seen[name] {
			t.Fatalf("nome repetido: %q", name)
		}
		if !strings.HasPrefix(name, EntryPrefix) {
			t.Fatalf("nome %q deveria comecar com %q", name, EntryPrefix)
		}
		seen[name] = true
	}
}
