package winutil

import (
	"bufio"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procGetStdHandle       = kernel32.NewProc("GetStdHandle")
	procGetConsoleMode     = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode     = kernel32.NewProc("SetConsoleMode")
	procGetConsoleWindow   = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcess  = kernel32.NewProc("GetConsoleProcessList")
	procSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
)

const (
	stdOutputHandle                 = ^uintptr(10) // -11
	enableVirtualTerminalProcessing = 0x0004
)

// codePageUTF8 e a code page do console para UTF-8. Sem ela, os acentos e os
// simbolos do checklist saem corrompidos no console padrao do Windows, que
// ainda usa a code page regional.
const codePageUTF8 = 65001

// EnableVT liga o processamento de sequencias ANSI no console e coloca a saida
// em UTF-8.
//
// Devolve false quando a saida nao e um console de verdade (redirecionada para
// arquivo ou pipe, por exemplo). Nesse caso a interface cai para o modo
// sequencial, sem redesenho.
func EnableVT() bool {
	procSetConsoleOutputCP.Call(codePageUTF8)

	h, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if h == 0 || h == uintptr(syscall.InvalidHandle) {
		return false
	}

	var mode uint32
	if r, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode))); r == 0 {
		return false
	}
	if mode&enableVirtualTerminalProcessing != 0 {
		return true
	}
	r, _, _ := procSetConsoleMode.Call(h, uintptr(mode|enableVirtualTerminalProcessing))
	return r != 0
}

// LaunchedByDoubleClick informa se o programa foi aberto por duplo clique, caso
// em que o console fecha junto com o processo e o usuario nao conseguiria ler o
// resultado sem uma pausa no final.
//
// A deteccao usa o numero de processos ligados ao console: quando so existe o
// nosso, o console foi criado para ele.
func LaunchedByDoubleClick() bool {
	if w, _, _ := procGetConsoleWindow.Call(); w == 0 {
		return false
	}
	var pids [4]uint32
	n, _, _ := procGetConsoleProcess.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	return n == 1
}

// WaitForEnter segura o console aberto ate o usuario apertar Enter.
func WaitForEnter() {
	bufio.NewReader(os.Stdin).ReadString('\n')
}
