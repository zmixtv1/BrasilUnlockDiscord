package vpn

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"brasilunlockdiscord/internal/logging"
)

// EntryPrefix e o prefixo das entradas temporarias criadas no phonebook.
//
// Cada tentativa de conexao usa um nome proprio ("BrasilUnlockDiscord-tmp-1",
// "BrasilUnlockDiscord-tmp-2", ...). Isso nao e capricho: quando uma discagem estoura o
// tempo, o Windows deixa aquela entrada presa no estado "sendo estabelecida", e
// qualquer nova discagem no mesmo nome falha na hora com o erro RAS 756 — o
// problema atravessa ate execucoes diferentes do programa. Com um nome novo por
// tentativa, uma entrada presa nao contamina as seguintes.
const EntryPrefix = "BrasilUnlockDiscord-tmp"

// DialTimeout e uma rede de seguranca, nao o limite de espera pretendido.
//
// O rasdial desiste sozinho de um servidor morto em cerca de 21 segundos, e
// esse caminho e o unico seguro: interromper a discagem no meio mata o processo
// mas deixa a tentativa viva dentro do servico do Windows, segurando a porta do
// WAN Miniport (SSTP). Depois disso, toda conexao SSTP da maquina passa a
// falhar com o erro 633 ate o servico RasMan ser reiniciado — inclusive fora
// deste programa. Por isso o valor fica bem acima do tempo natural de falha: se
// ele chegar a disparar, algo saiu muito do previsto e a fase de conexao inteira
// e abortada.
const DialTimeout = 45 * time.Second

// settlePause e a pausa curta entre uma tentativa frustrada e a proxima.
const settlePause = 500 * time.Millisecond

// Credenciais publicas do VPN Gate, iguais para todos os relays e documentadas
// abertamente pelo projeto. Nao sao credenciais de nenhum usuario e por isso
// podem ficar no codigo.
const (
	gateUser = "vpn"
	gatePass = "vpn"
)

// Codigos do RAS que significam "essa conexao ja nao existe", ou seja, o estado
// que queremos ao desligar.
const (
	rasEntryNotFound  = 623
	rasNoConnection   = 668
	rasPortBusy       = 633
	rasAlreadyDialing = 756
)

// ErrEntryMissing indica que o rasdial nao encontrou a entrada no phonebook,
// ou seja, que a escrita do arquivo nao surtiu efeito.
var ErrEntryMissing = errors.New("entrada de VPN nao encontrada no phonebook")

// ErrPortBusy indica que o adaptador SSTP do Windows esta ocupado ou travado.
//
// Insistir nesse estado nao adianta: nenhum servidor vai conectar enquanto a
// porta nao for liberada, e cada tentativa a mais so faz o usuario esperar.
var ErrPortBusy = errors.New("o adaptador VPN do Windows esta ocupado")

// Connection gerencia as entradas temporarias de VPN e o seu ciclo de vida.
//
// O ciclo e sempre: Dial -> HangUp -> Cleanup. Cleanup precisa rodar mesmo em
// caso de erro ou Ctrl+C, para nao deixar VPN pendurada nem sujeira no
// phonebook do usuario.
type Connection struct {
	attempt int
	current string
}

// New cria o gerenciador das conexoes temporarias.
func New() *Connection { return &Connection{} }

// PhonebookPath devolve o caminho da nossa agenda de conexoes.
//
// O programa usa um arquivo proprio, passado ao rasdial por /PHONEBOOK, em vez
// de escrever no rasphone.pbk do usuario. Isso evita mexer nas VPNs que a
// pessoa ja tenha configurado e, principalmente, evita depender do formato e da
// codificacao de um arquivo que nao foi este programa que criou — se o arquivo
// existente estiver em outra codificacao, a entrada gerada sai invalida e
// nenhuma conexao funciona.
func PhonebookPath() string {
	return filepath.Join(logging.Dir(), "vpn.pbk")
}

// Dial tenta conectar ao servidor indicado usando uma entrada nova.
//
// A discagem em andamento e deliberadamente isolada do contexto do chamador:
// nem o tempo limite global nem um Ctrl+C podem corta-la no meio, porque
// interromper uma discagem SSTP prende a porta do adaptador e quebra as
// conexoes VPN da maquina inteira ate o servico RasMan reiniciar. O
// cancelamento e respeitado entre uma tentativa e outra, o que custa no maximo
// os poucos segundos que faltam para a discagem atual terminar sozinha.
func (c *Connection) Dial(_ context.Context, s Server, timeout time.Duration) error {
	c.attempt++
	c.current = entryNameFor(c.attempt)

	if err := c.ensureEntry(c.current, s.SSTPHost()); err != nil {
		return err
	}

	dialCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	out, err := rasdial(dialCtx, c.current, gateUser, gatePass, "/PHONEBOOK:"+PhonebookPath())
	if err == nil {
		return nil
	}

	if dialCtx.Err() != nil {
		// A rede de seguranca disparou: a discagem foi cortada no meio e a
		// porta do adaptador provavelmente ficou presa. Pedimos o desligamento
		// e sinalizamos para parar de tentar, porque as proximas tentativas so
		// bateriam no erro 633.
		_ = c.hangUpEntry(c.current)
		return fmt.Errorf("%w: tempo esgotado ao conectar em %s", ErrPortBusy, s.SSTPHost())
	}

	if code, ok := exitCode(err); ok {
		return classifyDialError(code, s.SSTPHost(), out)
	}
	return fmt.Errorf("falha ao executar rasdial: %w", err)
}

// HangUp desfaz a conexao atual. Nao e erro desligar algo que ja caiu.
func (c *Connection) HangUp() error {
	if c.current == "" {
		return nil
	}
	return c.hangUpEntry(c.current)
}

// Settle da um respiro curto entre uma tentativa frustrada e a proxima.
func (c *Connection) Settle(ctx context.Context) {
	_ = c.HangUp()
	select {
	case <-ctx.Done():
	case <-time.After(settlePause):
	}
}

// IsConnected informa se alguma entrada nossa aparece como conectada.
//
// A busca e pelo prefixo do nome, nao por texto do rasdial, porque a saida do
// comando vem no idioma do Windows do usuario.
func (c *Connection) IsConnected(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	out, err := rasdial(ctx)
	if err != nil {
		return false
	}
	return strings.Contains(out, EntryPrefix)
}

// Reconcile desfaz sobras de execucoes anteriores que nao terminaram direito —
// processo morto a forca, queda de energia, travamento.
//
// A nossa agenda so tem entradas se a execucao anterior nao chegou a limpar,
// entao a presenca do arquivo ja denuncia o problema, e os nomes guardados nele
// sao exatamente os que precisam ser desligados.
func (c *Connection) Reconcile(ctx context.Context) bool {
	leftovers := c.leftoverEntries()
	if len(leftovers) == 0 {
		return false
	}
	for _, name := range leftovers {
		_ = c.hangUpEntry(name)
	}
	_ = c.Cleanup()
	return true
}

// Cleanup apaga a nossa agenda de conexoes.
//
// Como o arquivo e exclusivo do programa, basta remove-lo inteiro: nao ha
// entrada de terceiros para preservar.
func (c *Connection) Cleanup() error {
	err := os.Remove(PhonebookPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// leftoverEntries lista entradas nossas presentes no phonebook.
func (c *Connection) leftoverEntries() []string {
	data, err := os.ReadFile(PhonebookPath())
	if err != nil {
		return nil
	}
	_, names := stripSectionsWithPrefix(string(data), EntryPrefix)
	return names
}

// ensureEntry grava a entrada apontando para o servidor indicado.
//
// Escreve direto o arquivo de agenda em vez de usar os cmdlets do PowerShell:
// e instantaneo, nao depende de PowerShell e o formato foi conferido contra um
// arquivo gerado pelo proprio Windows.
func (c *Connection) ensureEntry(name, host string) error {
	path := PhonebookPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("nao foi possivel criar a pasta do phonebook: %w", err)
	}

	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("nao foi possivel ler o phonebook: %w", err)
	}

	// Preserva as tentativas anteriores desta execucao: uma discagem que
	// ficou presa ainda precisa da sua entrada para poder ser desligada.
	content := stripSection(string(existing), name)
	if content != "" && !strings.HasSuffix(content, "\r\n") {
		content += "\r\n"
	}

	guid, err := randomGUID()
	if err != nil {
		return err
	}
	content += renderEntry(name, host, guid)

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("nao foi possivel gravar o phonebook: %w", err)
	}
	return nil
}

func (c *Connection) hangUpEntry(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	_, err := rasdial(ctx, name, "/disconnect")
	if err == nil {
		return nil
	}
	// "Nao existe essa conexao" e exatamente o estado desejado.
	if code, ok := exitCode(err); ok {
		switch code {
		case rasEntryNotFound, rasNoConnection, rasAlreadyDialing:
			return nil
		}
	}
	return err
}

// rasdial executa o cliente RAS nativo do Windows com a janela oculta.
func rasdial(ctx context.Context, args ...string) (string, error) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "rasdial.exe")
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// entryNameFor devolve o nome da entrada de uma tentativa.
func entryNameFor(attempt int) string {
	return fmt.Sprintf("%s-%d", EntryPrefix, attempt)
}

// classifyDialError traduz o codigo de saida do rasdial.
//
// A distincao que importa e entre "esse servidor nao serve" (tenta o proximo) e
// "o adaptador do Windows esta indisponivel" (parar, porque nenhum servidor vai
// conectar enquanto isso durar).
func classifyDialError(code int, host, out string) error {
	switch code {
	case rasEntryNotFound:
		return ErrEntryMissing
	case rasPortBusy, rasAlreadyDialing:
		return fmt.Errorf("%w (erro RAS %d)", ErrPortBusy, code)
	}
	return fmt.Errorf("erro RAS %d ao conectar em %s: %s", code, host, firstLine(out))
}

func exitCode(err error) (int, bool) {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), true
	}
	return 0, false
}

// firstLine reduz a saida do rasdial a uma linha aproveitavel para o log.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func randomGUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("nao foi possivel gerar identificador: %w", err)
	}
	return strings.ToUpper(hex.EncodeToString(b[:])), nil
}
