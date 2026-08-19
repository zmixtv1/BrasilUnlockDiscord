package discord

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"
	"time"

	"brasilunlockdiscord/internal/winutil"
)

// gracePeriod e quanto tempo o Discord ganha para fechar sozinho antes de ser
// encerrado a forca.
const gracePeriod = 8 * time.Second

// Start inicia o Discord e devolve o PID do processo criado.
//
// O processo e iniciado solto do BrasilUnlockDiscord: quando o launcher terminar, o
// Discord precisa continuar aberto.
func (d *Discord) Start() (int, error) {
	cmd := exec.Command(d.Executable)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if err := cmd.Start(); err != nil {
		if d.Updater == "" {
			return 0, fmt.Errorf("nao foi possivel iniciar o Discord: %w", err)
		}
		// Alternativa oficial do Squirrel, que e o que o atalho do menu Iniciar
		// usa. Ajuda quando o executavel da versao foi substituido no meio de
		// uma atualizacao.
		cmd = exec.Command(d.Updater, "--processStart", d.ExeName)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err != nil {
			return 0, fmt.Errorf("nao foi possivel iniciar o Discord: %w", err)
		}
	}

	pid := cmd.Process.Pid
	// Release desliga o processo filho do nosso: sem isso o Go manteria um
	// handle esperando pelo termino.
	_ = cmd.Process.Release()
	return pid, nil
}

// KillRunning fecha instancias do Discord que ja estejam abertas.
//
// Sem isso o passo seguinte nao teria efeito: iniciar o executavel com o
// Discord ja aberto apenas traz a janela existente para a frente, e essa janela
// mantem as conexoes feitas com o IP antigo — a premissa inteira do programa
// dependeria de algo que nao aconteceu.
func (d *Discord) KillRunning(ctx context.Context) error {
	pids := d.PIDs()
	if len(pids) == 0 {
		return nil
	}

	winutil.RequestClose(pids)

	deadline := time.Now().Add(gracePeriod)
	for time.Now().Before(deadline) {
		if !d.IsRunning() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}

	for _, pid := range d.PIDs() {
		if err := winutil.Terminate(pid); err != nil {
			return fmt.Errorf("nao foi possivel encerrar o Discord (PID %d): %w", pid, err)
		}
	}

	// Confirma que a lista esvaziou antes de seguir.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !d.IsRunning() {
			return nil
		}
		time.Sleep(pollInterval)
	}
	if d.IsRunning() {
		return fmt.Errorf("o Discord continuou em execucao apos a tentativa de encerramento")
	}
	return nil
}
