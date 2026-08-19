// BrasilUnlockDiscord abre o Discord por trás de uma VPN estrangeira e desconecta em
// seguida.
//
// O programa usa a lista pública do VPN Gate e o cliente SSTP que já vem no
// Windows: não instala nada, não pede login e não guarda credencial nenhuma.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"brasilunlockdiscord/internal/app"
	"brasilunlockdiscord/internal/logging"
	"brasilunlockdiscord/internal/ui"
	"brasilunlockdiscord/internal/winutil"
)

func main() {
	os.Exit(run())
}

func run() int {
	pais := flag.String("pais", "",
		"código do país a forçar (ex.: US, JP). Vazio usa o melhor servidor disponível")
	verbose := flag.Bool("verbose", false, "também escreve o log no terminal")
	mostrarVersao := flag.Bool("versao", false, "mostra a versão e sai")
	diagnostico := flag.Bool("diagnostico", false,
		"testa só a VPN (conecta, confirma o país e desconecta) sem mexer no Discord")
	manterVPN := flag.Bool("manter-vpn", false,
		"mantém a VPN ligada até você apertar Enter, em vez de desconectar sozinho")
	espera := flag.Int("espera", 0,
		"segundos mínimos de espera pelo login do Discord (padrão 20)")
	flag.Parse()

	if *mostrarVersao {
		fmt.Println("BrasilUnlockDiscord " + app.Version)
		return app.ExitOK
	}

	vt := winutil.EnableVT()
	pause := winutil.LaunchedByDoubleClick()

	log, closeLog := logging.New(*verbose)
	defer closeLog()

	view := ui.New(vt)
	machine := app.NewMachine(app.Config{
		ForceCountry: strings.ToUpper(strings.TrimSpace(*pais)),
		Diagnostics:  *diagnostico,
		KeepVPN:      *manterVPN,
		MinWait:      time.Duration(*espera) * time.Second,
	}, log, view)

	ctx, cancel := context.WithTimeout(context.Background(), app.TotalTimeout)
	defer cancel()

	// Ctrl+C precisa desfazer a VPN e limpar o phonebook: sair deixando um
	// túnel de pé seria pior do que nunca ter conectado.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		cancel()
	}()

	err := machine.Run(ctx)

	// A limpeza roda sempre, inclusive quando o fluxo falhou no meio.
	machine.Cleanup()
	view.Close()

	code := app.ExitOK
	if err != nil {
		code = app.ExitCodeOf(err)
		log.Error("Failed", "error", err)
		fmt.Fprintln(os.Stderr, "  "+userMessage(err))
	} else {
		fmt.Println("  " + machine.Summary())
	}

	fmt.Println("  Log: " + logging.LogDir())

	if pause {
		fmt.Print("\n  Pressione Enter para fechar...")
		winutil.WaitForEnter()
	}
	return code
}

// userMessage extrai a mensagem em português preparada para o usuário final,
// deixando o detalhe técnico apenas no arquivo de log.
func userMessage(err error) string {
	var appErr *app.Error
	if errors.As(err, &appErr) {
		return appErr.UserMsg
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "O tempo limite foi atingido. Tente novamente."
	}
	if errors.Is(err, context.Canceled) {
		return "Operação cancelada."
	}
	return err.Error()
}
