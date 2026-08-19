package discord

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSortAppDirsDesc(t *testing.T) {
	tests := []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name:  "ordena por numero, nao por texto",
			input: []string{"app-1.0.999", "app-1.0.1000", "app-1.0.9043"},
			want:  []string{"app-1.0.9043", "app-1.0.1000", "app-1.0.999"},
		},
		{
			name:  "caso real da maquina",
			input: []string{"app-1.0.9043", "app-1.0.9253", "app-1.0.9251"},
			want:  []string{"app-1.0.9253", "app-1.0.9251", "app-1.0.9043"},
		},
		{
			name:  "quantidade diferente de segmentos",
			input: []string{"app-1.0", "app-1.0.1"},
			want:  []string{"app-1.0.1", "app-1.0"},
		},
		{
			name:  "nome nao numerico vai para o fim",
			input: []string{"app-beta", "app-1.0.5"},
			want:  []string{"app-1.0.5", "app-beta"},
		},
		{
			name:  "lista vazia",
			input: nil,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SortAppDirsDesc(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("tamanho = %d, quero %d (%v)", len(got), len(tt.want), got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("posicao %d = %q, quero %q (completo: %v)", i, got[i], tt.want[i], got)
				}
			}
		})
	}
}

func TestSortAppDirsDescNaoAlteraEntrada(t *testing.T) {
	input := []string{"app-1.0.1", "app-2.0.0"}
	SortAppDirsDesc(input)
	if input[0] != "app-1.0.1" {
		t.Errorf("a entrada foi modificada: %v", input)
	}
}

func TestNewestApp(t *testing.T) {
	tests := []struct {
		name string
		// dirs mapeia pasta -> se contem o executavel
		dirs        map[string]bool
		wantVersion string
		wantOK      bool
	}{
		{
			name: "pastas antigas sem o executavel sao ignoradas",
			dirs: map[string]bool{
				"app-1.0.9043": false,
				"app-1.0.9251": false,
				"app-1.0.9253": true,
			},
			wantVersion: "1.0.9253",
			wantOK:      true,
		},
		{
			name: "cai para a versao anterior quando a mais nova esta vazia",
			dirs: map[string]bool{
				"app-1.0.9251": true,
				"app-1.0.9253": false,
			},
			wantVersion: "1.0.9251",
			wantOK:      true,
		},
		{
			name:   "nenhuma pasta tem o executavel",
			dirs:   map[string]bool{"app-1.0.1": false},
			wantOK: false,
		},
		{
			name:   "sem pastas app-",
			dirs:   map[string]bool{},
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			for dir, withExe := range tt.dirs {
				full := filepath.Join(base, dir)
				if err := os.MkdirAll(full, 0o755); err != nil {
					t.Fatal(err)
				}
				if withExe {
					exe := filepath.Join(full, "Discord.exe")
					if err := os.WriteFile(exe, []byte("x"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}

			version, exe, ok := newestApp(base, "Discord.exe")
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, quero %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if version != tt.wantVersion {
				t.Errorf("versao = %q, quero %q", version, tt.wantVersion)
			}
			if !strings.HasSuffix(exe, filepath.Join("app-"+tt.wantVersion, "Discord.exe")) {
				t.Errorf("caminho inesperado: %q", exe)
			}
		})
	}
}

func TestNewestAppIgnoraDiretorioInexistente(t *testing.T) {
	if _, _, ok := newestApp(filepath.Join(t.TempDir(), "nao-existe"), "Discord.exe"); ok {
		t.Error("deveria devolver ok=false para diretorio inexistente")
	}
}

// Uma pasta app-* com o nome certo mas que seja um arquivo, nao um diretorio,
// nao pode ser confundida com instalacao.
func TestNewestAppIgnoraArquivoComNomeDePasta(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "app-9.9.9"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := newestApp(base, "Discord.exe"); ok {
		t.Error("arquivo com nome app-* nao deveria ser aceito")
	}
}
