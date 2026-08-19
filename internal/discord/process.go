package discord

import (
	"context"
	"fmt"
	"time"

	"brasilunlockdiscord/internal/winutil"
)

// windowClass e a classe de janela usada por aplicativos Electron.
const windowClass = "Chrome_WidgetWin_1"

const pollInterval = 500 * time.Millisecond

// stableChecks e por quantas leituras seguidas a contagem de processos precisa
// ficar parada para o Discord ser considerado carregado.
//
// O Electron sobe processos auxiliares em ondas durante a partida (render, GPU,
// utilitarios) e a contagem so estabiliza quando ele termina de montar a
// interface e concluir o login. Enquanto ela ainda muda, o aplicativo esta no
// meio do carregamento.
const stableChecks = 10 // 5 segundos parados

// PIDs devolve os processos do Discord em execucao.
func (d *Discord) PIDs() []uint32 {
	pids, err := winutil.FindProcesses(d.ExeName)
	if err != nil {
		return nil
	}
	return pids
}

// IsRunning informa se ha ao menos um processo do Discord ativo.
func (d *Discord) IsRunning() bool { return len(d.PIDs()) > 0 }

// WaitUntilRunning espera o Discord terminar de carregar, nao apenas aparecer.
//
// A janela surge em poucos segundos, mas nesse momento o aplicativo ainda esta
// fazendo login. Sair da espera ai seria o pior resultado possivel para este
// programa: a VPN cairia justamente durante o login, que e a conexao que mais
// importa. Por isso a espera exige tres coisas ao mesmo tempo — tempo minimo
// cumprido, janela aberta e contagem de processos estavel — e so entao conclui.
func (d *Discord) WaitUntilRunning(ctx context.Context, min, max time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, max)
	defer cancel()

	start := time.Now()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	lastCount := -1
	stable := 0
	sawProcess := false

	for {
		pids := d.PIDs()
		count := len(pids)
		if count > 0 {
			sawProcess = true
		}

		if count == lastCount && count > 0 {
			stable++
		} else {
			stable = 0
		}
		lastCount = count

		loaded := stable >= stableChecks &&
			time.Since(start) >= min &&
			winutil.HasWindowOfClass(pids, windowClass)
		if loaded {
			return nil
		}

		select {
		case <-ctx.Done():
			if sawProcess && d.IsRunning() {
				// Estourou o tempo mas o Discord esta de pe. Seguir e melhor do
				// que tratar como falha: ele ja teve bastante tempo de conexao.
				return nil
			}
			return fmt.Errorf("o Discord nao iniciou em %s", max)
		case <-ticker.C:
		}
	}
}
