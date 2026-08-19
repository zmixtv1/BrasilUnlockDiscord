// Package discord localiza, inicia e acompanha o cliente do Discord.
package discord

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ErrNotFound indica que nenhuma instalacao do Discord foi localizada.
var ErrNotFound = errors.New("Discord nao encontrado")

// flavor descreve uma variante do cliente (estavel, PTB, Canary).
type flavor struct {
	dir   string // pasta dentro de %LOCALAPPDATA%
	exe   string // nome do executavel
	label string
}

// Ordem de preferencia: a versao estavel primeiro.
var flavors = []flavor{
	{dir: "Discord", exe: "Discord.exe", label: "Discord"},
	{dir: "DiscordPTB", exe: "DiscordPTB.exe", label: "Discord PTB"},
	{dir: "DiscordCanary", exe: "DiscordCanary.exe", label: "Discord Canary"},
}

// Discord e a instalacao encontrada.
type Discord struct {
	Executable string // caminho completo do .exe
	Updater    string // Update.exe do Squirrel, usado como alternativa
	ExeName    string // nome do processo, ex.: "Discord.exe"
	Label      string // nome amigavel para a interface
	Version    string // ex.: "1.0.9253"
}

// Find procura a instalacao do Discord.
func Find() (*Discord, error) {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		return nil, ErrNotFound
	}

	for _, f := range flavors {
		base := filepath.Join(root, f.dir)
		version, exe, ok := newestApp(base, f.exe)
		if !ok {
			continue
		}
		d := &Discord{
			Executable: exe,
			ExeName:    f.exe,
			Label:      f.label,
			Version:    version,
		}
		if updater := filepath.Join(base, "Update.exe"); fileExists(updater) {
			d.Updater = updater
		}
		return d, nil
	}
	return nil, ErrNotFound
}

// newestApp devolve a pasta app-* de maior versao que realmente contenha o
// executavel.
//
// A checagem do arquivo e obrigatoria, nao uma precaucao teorica: o Discord
// deixa para tras pastas de versoes antigas ja esvaziadas, e escolher a maior
// versao pelo nome levaria a um caminho inexistente.
func newestApp(base, exeName string) (version, exePath string, ok bool) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return "", "", false
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "app-") {
			names = append(names, e.Name())
		}
	}

	for _, name := range SortAppDirsDesc(names) {
		candidate := filepath.Join(base, name, exeName)
		if fileExists(candidate) {
			return strings.TrimPrefix(name, "app-"), candidate, true
		}
	}
	return "", "", false
}

// SortAppDirsDesc ordena nomes "app-1.0.9253" da versao mais nova para a mais
// antiga, comparando numero a numero.
//
// Comparar como texto daria errado no primeiro salto de digito: "app-1.0.999"
// viria depois de "app-1.0.1000".
func SortAppDirsDesc(names []string) []string {
	out := append([]string(nil), names...)
	sort.SliceStable(out, func(i, j int) bool {
		return compareVersions(parseVersion(out[i]), parseVersion(out[j])) > 0
	})
	return out
}

func parseVersion(name string) []int {
	raw := strings.TrimPrefix(name, "app-")
	parts := strings.Split(raw, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			// Segmento nao numerico conta como 0: uma pasta com nome estranho
			// vai para o fim da fila em vez de derrubar a ordenacao.
			n = 0
		}
		nums = append(nums, n)
	}
	return nums
}

func compareVersions(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
