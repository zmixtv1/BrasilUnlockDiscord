// Package app implementa o fluxo do BrasilUnlockDiscord como uma maquina de estados.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"brasilunlockdiscord/internal/discord"
	"brasilunlockdiscord/internal/network"
	"brasilunlockdiscord/internal/ui"
	"brasilunlockdiscord/internal/vpn"
	"brasilunlockdiscord/internal/winutil"
)

// Limites de tempo de cada etapa. Nenhuma operacao pode ficar presa: o programa
// e feito para ser clicado e esquecido.
const (
	TotalTimeout      = 10 * time.Minute
	DisconnectTimeout = 20 * time.Second
	CandidateCount    = 5
)

// Tempos de espera do Discord.
//
// O minimo e generoso de proposito. A janela do Discord aparece em poucos
// segundos, mas o login ainda esta acontecendo atras dela, e derrubar a VPN
// nesse instante desperdicaria justamente a conexao que o programa existe para
// proteger. Esperar mais custa alguns segundos; esperar de menos custa o efeito
// inteiro.
const (
	DiscordMinWait = 20 * time.Second
	DiscordMaxWait = 120 * time.Second
)

// Config sao as opcoes de linha de comando.
type Config struct {
	// ForceCountry restringe a selecao a um pais (codigo ISO). Vazio significa
	// "o melhor servidor disponivel, seja qual for o pais".
	ForceCountry string
	// Diagnostics testa apenas a VPN: conecta, confirma o pais e desconecta,
	// sem procurar, fechar nem abrir o Discord.
	Diagnostics bool
	// MinWait sobrescreve o tempo minimo de espera pelo Discord. Zero usa o
	// padrao.
	MinWait time.Duration
	// KeepVPN segura a VPN ligada ate o usuario apertar Enter, em vez de
	// desconectar assim que o Discord sobe.
	//
	// Serve para descobrir como um bloqueio e aplicado: se algo funciona com a
	// VPN ligada e para de funcionar quando ela cai, o bloqueio e avaliado a
	// cada requisicao; se continua funcionando, foi decidido na abertura da
	// sessao; se nao funciona nem com a VPN ligada, nao depende do IP.
	KeepVPN bool
}

// Machine executa o fluxo completo.
type Machine struct {
	cfg Config
	log *slog.Logger
	ui  *ui.Checklist

	conn       *vpn.Connection
	dc         *discord.Discord
	base       network.Result
	servers    []vpn.Server
	vpnRes     *vpn.Result
	connectErr error
}

// NewMachine monta o fluxo e registra os passos da interface.
func NewMachine(cfg Config, log *slog.Logger, view *ui.Checklist) *Machine {
	view.Add("windows", "Verificando Windows")
	if !cfg.Diagnostics {
		view.Add("discord", "Procurando o Discord")
	}
	view.Add("baseline", "Consultando seu IP")
	view.Add("servers", "Buscando servidores")
	view.Add("connect", "Conectando à VPN")
	view.Add("verify", "Confirmando IP estrangeiro")
	if !cfg.Diagnostics {
		view.Add("launch", "Abrindo o Discord")
		view.Add("wait", "Aguardando o Discord iniciar")
	}
	view.Add("disconnect", "Desconectando a VPN")

	return &Machine{cfg: cfg, log: log, ui: view, conn: vpn.New()}
}

// Cleanup desfaz tudo o que a maquina criou. Precisa ser seguro para chamar
// mais de uma vez e em qualquer momento, inclusive apos Ctrl+C.
func (m *Machine) Cleanup() {
	if err := m.conn.HangUp(); err != nil {
		m.log.Warn("HangUp during cleanup failed", "error", err)
	}
	if err := m.conn.Cleanup(); err != nil {
		m.log.Warn("Phonebook cleanup failed", "error", err)
	}
}

// Run percorre os estados ate DONE ou ate um erro fatal.
func (m *Machine) Run(ctx context.Context) error {
	handlers := map[State]func(context.Context) (State, error){
		StateCheckWindows:     m.checkWindows,
		StateFindDiscord:      m.findDiscord,
		StateBaselineIP:       m.baselineIP,
		StateFetchServers:     m.fetchServers,
		StateConnectVPN:       m.connectVPN,
		StateVerifyIP:         m.verifyIP,
		StateCloseDiscord:     m.closeDiscord,
		StateStartDiscord:     m.startDiscord,
		StateWaitDiscord:      m.waitDiscord,
		StateDisconnectVPN:    m.disconnectVPN,
		StateVerifyDisconnect: m.verifyDisconnect,
		StateCleanup:          m.cleanupState,
	}

	m.log.Info("Starting application", "version", Version, "force_country", m.cfg.ForceCountry)
	m.reconcile(ctx)

	state := StateCheckWindows
	for state != StateDone {
		handler, ok := handlers[state]
		if !ok {
			return fail(ExitGeneric, "Estado interno desconhecido.", fmt.Errorf("estado %v", state))
		}
		m.log.Info("State", "state", state.String())

		next, err := handler(ctx)
		if err != nil {
			return err
		}
		state = next
	}

	m.log.Info("Finished")
	return nil
}

func (m *Machine) checkWindows(context.Context) (State, error) {
	if runtime.GOOS != "windows" {
		m.ui.Fail("windows", "sistema não suportado")
		return StateDone, fail(ExitNotWindows,
			"Este programa funciona apenas no Windows.", nil)
	}
	if runtime.GOARCH != "amd64" {
		m.ui.Fail("windows", "arquitetura não suportada")
		return StateDone, fail(ExitNotAMD64,
			"Este programa precisa de um Windows 64 bits (x64).", nil)
	}
	m.ui.Done("windows", "")
	if m.cfg.Diagnostics {
		return StateBaselineIP, nil
	}
	return StateFindDiscord, nil
}

// afterVPN e o destino depois que a VPN sobe (ou falha): no modo normal segue
// para o Discord, no diagnostico vai direto desligar.
func (m *Machine) afterVPN() State {
	if m.cfg.Diagnostics {
		return StateDisconnectVPN
	}
	return StateCloseDiscord
}

// reconcile limpa restos de uma execucao anterior que nao terminou direito.
func (m *Machine) reconcile(ctx context.Context) {
	if m.conn.Reconcile(ctx) {
		m.log.Warn("Stale VPN connection from a previous run was disconnected")
		m.ui.Printf("  [!] Uma conexão VPN de uma execução anterior foi encerrada.")
	}
}

func (m *Machine) findDiscord(context.Context) (State, error) {
	m.ui.Start("discord")

	dc, err := discord.Find()
	if err != nil {
		m.ui.Fail("discord", "não encontrado")
		return StateDone, fail(ExitDiscordNotFound,
			"O Discord não foi encontrado neste computador.\n"+
				"  Instale o Discord em https://discord.com/download e rode novamente.", err)
	}
	m.dc = dc
	m.log.Info("Discord found", "path", dc.Executable, "version", dc.Version)
	m.ui.Done("discord", dc.Label+" "+dc.Version)
	return StateBaselineIP, nil
}

func (m *Machine) baselineIP(ctx context.Context) (State, error) {
	m.ui.Start("baseline")

	base, err := network.Lookup(ctx)
	if err != nil {
		// Sem baseline o programa ainda funciona: a verificacao passa a exigir
		// apenas que o pais obtido seja conhecido. Avisar e seguir e melhor do
		// que abortar por causa de um servico de IP fora do ar.
		m.log.Warn("Baseline lookup failed", "error", err)
		m.ui.Warn("baseline", "não foi possível consultar")
		return StateFetchServers, nil
	}
	m.base = base
	m.log.Info("Baseline detected", "ip", base.IP, "country", base.Country)
	m.ui.Done("baseline", fmt.Sprintf("%s (%s)", base.IP, orUnknown(base.Country)))
	return StateFetchServers, nil
}

func (m *Machine) fetchServers(ctx context.Context) (State, error) {
	m.ui.Start("servers")

	all, err := vpn.FetchServers(ctx)
	if err != nil {
		m.ui.Fail("servers", "falha ao obter a lista")
		return StateDone, fail(ExitServerList,
			"Não foi possível obter a lista de servidores VPN.\n"+
				"  Verifique sua conexão com a internet e tente de novo.", err)
	}

	exclude := []string{"BR"}
	if m.base.Country != "" {
		exclude = append(exclude, m.base.Country)
	}
	last, _ := vpn.LoadLastGood()

	m.servers = vpn.Rank(all, vpn.RankOptions{
		ExcludeCountries: exclude,
		ForceCountry:     m.cfg.ForceCountry,
		PreferHost:       last.HostName,
		Limit:            CandidateCount,
	})
	m.log.Info("Server list loaded",
		"total", len(all), "candidates", len(m.servers), "preferred", last.HostName)

	if len(m.servers) == 0 {
		msg := "Nenhum servidor VPN utilizável foi encontrado agora."
		if m.cfg.ForceCountry != "" {
			msg = fmt.Sprintf("Nenhum servidor disponível em %s no momento.\n"+
				"  Rode sem --pais para usar o melhor servidor disponível.", m.cfg.ForceCountry)
		}
		m.ui.Fail("servers", "nenhum candidato")
		return StateDone, fail(ExitNoServers, msg, nil)
	}

	m.ui.Done("servers", fmt.Sprintf("%d no ar, %d candidatos", len(all), len(m.servers)))
	return StateConnectVPN, nil
}

func (m *Machine) connectVPN(ctx context.Context) (State, error) {
	m.ui.Start("connect")

	progress := func(s vpn.Server, attempt, total int) {
		m.ui.Detail("connect", fmt.Sprintf("%s (%d/%d)", s.CountryLong, attempt, total))
	}

	res, err := vpn.Connect(ctx, m.log, m.conn, m.servers, m.base, progress)
	if err != nil {
		// Falhar aqui nao e fatal: abrir o Discord sem VPN e melhor do que nao
		// abrir o Discord. O usuario e avisado do que aconteceu.
		m.log.Warn("All candidates failed", "error", err)
		m.connectErr = err
		m.ui.Warn("connect", connectWarning(err))
		if !m.cfg.Diagnostics {
			m.ui.Warn("verify", "seguindo com seu IP normal")
		}
		return m.afterVPN(), nil
	}

	m.vpnRes = res
	m.ui.Done("connect", res.Server.CountryLong+" - "+res.Server.HostName)
	return StateVerifyIP, nil
}

func (m *Machine) verifyIP(context.Context) (State, error) {
	// A confirmacao ja aconteceu dentro de vpn.Connect: uma tentativa so e
	// aceita depois que o IP publico muda de pais. Aqui apenas reportamos.
	m.ui.Done("verify", fmt.Sprintf("%s (%s)", m.vpnRes.IP, m.vpnRes.Country))
	return m.afterVPN(), nil
}

func (m *Machine) closeDiscord(ctx context.Context) (State, error) {
	if !m.dc.IsRunning() {
		return StateStartDiscord, nil
	}

	m.ui.Start("launch")
	m.ui.Detail("launch", "fechando a instância aberta")
	m.log.Info("Closing running Discord")

	if err := m.dc.KillRunning(ctx); err != nil {
		m.ui.Fail("launch", "não foi possível fechar o Discord")
		return StateDone, fail(ExitDiscordKill,
			"O Discord já estava aberto e não foi possível fechá-lo.\n"+
				"  Feche o Discord manualmente e rode novamente.", err)
	}
	return StateStartDiscord, nil
}

func (m *Machine) startDiscord(context.Context) (State, error) {
	m.ui.Start("launch")

	pid, err := m.dc.Start()
	if err != nil {
		m.ui.Fail("launch", "falha ao iniciar")
		return StateDone, fail(ExitDiscordStart,
			"Não foi possível iniciar o Discord.", err)
	}
	m.log.Info("Starting Discord", "pid", pid, "path", m.dc.Executable)
	m.ui.Done("launch", "")
	return StateWaitDiscord, nil
}

func (m *Machine) waitDiscord(ctx context.Context) (State, error) {
	m.ui.Start("wait")

	minWait := DiscordMinWait
	if m.cfg.MinWait > 0 {
		minWait = m.cfg.MinWait
	}
	m.ui.Detail("wait", fmt.Sprintf("aguardando o login concluir (min %s)", minWait))

	if err := m.dc.WaitUntilRunning(ctx, minWait, DiscordMaxWait); err != nil {
		m.ui.Fail("wait", "não iniciou a tempo")
		return StateDone, fail(ExitDiscordStart,
			"O Discord foi iniciado mas não respondeu a tempo.", err)
	}
	m.log.Info("Discord process detected")
	m.ui.Done("wait", "")
	return StateDisconnectVPN, nil
}

func (m *Machine) disconnectVPN(context.Context) (State, error) {
	if m.vpnRes == nil {
		m.ui.Warn("disconnect", "não havia VPN conectada")
		return StateCleanup, nil
	}

	if m.cfg.KeepVPN {
		m.ui.Warn("disconnect", "segurando a VPN a seu pedido")
		m.ui.Printf("\n  VPN ligada via %s (%s). Use o Discord à vontade.\n"+
			"  Quando terminar, aperte Enter aqui para desconectar.",
			m.vpnRes.Server.CountryLong, m.vpnRes.IP)
		m.log.Info("Holding VPN up at user request")
		winutil.WaitForEnter()
	}

	m.ui.Start("disconnect")
	m.log.Info("Disconnecting VPN")

	if err := m.conn.HangUp(); err != nil {
		m.ui.Fail("disconnect", "falha ao desconectar")
		// O Discord ja esta aberto, entao nao desfazemos nada; apenas avisamos
		// para o usuario poder desconectar pela tela de VPN do Windows.
		return StateCleanup, fail(ExitDisconnect,
			"O Discord abriu, mas a VPN não desconectou.\n"+
				"  Desconecte manualmente em Configurações → Rede e Internet → VPN.", err)
	}
	return StateVerifyDisconnect, nil
}

func (m *Machine) verifyDisconnect(ctx context.Context) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, DisconnectTimeout)
	defer cancel()

	deadline := time.Now().Add(DisconnectTimeout)
	for time.Now().Before(deadline) {
		if !m.conn.IsConnected(ctx) {
			m.log.Info("VPN disconnected")
			m.ui.Done("disconnect", "")
			return StateCleanup, nil
		}
		time.Sleep(500 * time.Millisecond)
	}

	m.ui.Warn("disconnect", "ainda aparece conectada")
	m.log.Warn("VPN still reported as connected after hangup")
	return StateCleanup, nil
}

func (m *Machine) cleanupState(context.Context) (State, error) {
	if err := m.conn.Cleanup(); err != nil {
		m.log.Warn("Phonebook cleanup failed", "error", err)
	}
	return StateDone, nil
}

// connectWarning traduz a falha de conexão para o rótulo curto do checklist.
//
// Causas diferentes precisam de textos diferentes: quando todas apareciam como
// "nenhum servidor respondeu", não dava para saber, a partir do relato de quem
// rodou, se o problema era a rede da pessoa, o adaptador do Windows ou a nossa
// agenda de conexões.
func connectWarning(err error) string {
	switch {
	case errors.Is(err, vpn.ErrPortBusy):
		return "adaptador VPN do Windows ocupado"
	case errors.Is(err, vpn.ErrEntryMissing):
		return "o Windows recusou a configuração de VPN"
	default:
		return "nenhum servidor aceitou a conexão"
	}
}

// Summary e o texto final mostrado depois do checklist.
func (m *Machine) Summary() string {
	if m.vpnRes != nil {
		if m.cfg.Diagnostics {
			return fmt.Sprintf("VPN funcionando: saiu por %s (%s) e desconectou normalmente.",
				m.vpnRes.Server.CountryLong, m.vpnRes.Country)
		}
		return fmt.Sprintf("Discord aberto via %s e a VPN já foi desconectada.",
			m.vpnRes.Server.CountryLong)
	}

	// O adaptador preso e o unico caso em que insistir nao resolve e o usuario
	// precisa fazer alguma coisa, entao a dica vai junto.
	if errors.Is(m.connectErr, vpn.ErrPortBusy) {
		return "O adaptador de VPN do Windows está ocupado ou travado.\n" +
			"  Reinicie o computador (ou rode 'Restart-Service RasMan -Force' como\n" +
			"  administrador) e tente novamente."
	}
	if errors.Is(m.connectErr, vpn.ErrEntryMissing) {
		return "O Windows recusou a configuração de VPN criada pelo programa.\n" +
			"  Isso costuma ser antivírus ou política do sistema bloqueando.\n" +
			"  Mande o arquivo de log para quem te passou o programa."
	}

	// Sem VPN, o programa fez o oposto do que existe para fazer. O aviso
	// precisa ser inconfundivel, senao a pessoa usa o Discord achando que
	// esta com IP estrangeiro.
	aviso := "ATENÇÃO: a VPN não conectou, então o Discord abriu com o SEU IP normal.\n" +
		"  Nenhum dos servidores testados aceitou a conexão. Isso costuma ser\n" +
		"  temporário — tente de novo em alguns minutos.\n" +
		"  Se persistir, mande o arquivo de log para quem te passou o programa."
	if m.cfg.Diagnostics {
		aviso = "Nenhum servidor VPN aceitou a conexão agora.\n" +
			"  Costuma ser temporário; tente de novo em alguns minutos."
	}
	if detalhe := ultimoErro(m.connectErr); detalhe != "" {
		aviso += "\n  Última falha: " + detalhe
	}
	return aviso
}

// ultimoErro extrai a mensagem da falha mais recente para exibir na tela.
//
// O texto completo é longo e cheio de termos do RAS; aqui fica só o suficiente
// para quem receber um relato conseguir separar "servidor ruim" de "problema
// na máquina", sem precisar abrir o log.
func ultimoErro(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && i+2 < len(msg) {
		msg = msg[i+2:]
	}
	const limite = 140
	if len(msg) > limite {
		msg = msg[:limite] + "..."
	}
	return msg
}

func orUnknown(s string) string {
	if s == "" {
		return "país desconhecido"
	}
	return s
}
