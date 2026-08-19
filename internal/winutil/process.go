// Package winutil expoe as chamadas do Windows usadas pelo BrasilUnlockDiscord.
//
// Tudo aqui usa a biblioteca padrao (syscall + LazyDLL) em vez de dependencias
// externas, para o executavel final nao precisar de nada alem do proprio
// Windows.
package winutil

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32                     = syscall.NewLazyDLL("user32.dll")
	procEnumWindows            = user32.NewProc("EnumWindows")
	procGetWindowThreadProcess = user32.NewProc("GetWindowThreadProcessId")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procIsWindowVisible        = user32.NewProc("IsWindowVisible")
	procGetClassNameW          = user32.NewProc("GetClassNameW")
)

const wmClose = 0x0010

// FindProcesses devolve os PIDs de todos os processos com o nome informado.
//
// A comparacao ignora maiusculas porque o Windows nao diferencia, e aplicativos
// Electron como o Discord aparecem varias vezes (processo principal mais os
// auxiliares de render e GPU).
func FindProcesses(name string) ([]uint32, error) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("nao foi possivel listar processos: %w", err)
	}
	defer syscall.CloseHandle(snapshot)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := syscall.Process32First(snapshot, &entry); err != nil {
		return nil, fmt.Errorf("nao foi possivel listar processos: %w", err)
	}

	var pids []uint32
	for {
		if strings.EqualFold(utf16Name(entry.ExeFile[:]), name) {
			pids = append(pids, entry.ProcessID)
		}
		if err := syscall.Process32Next(snapshot, &entry); err != nil {
			break // ERROR_NO_MORE_FILES encerra a varredura
		}
	}
	return pids, nil
}

// Terminate encerra um processo a forca.
func Terminate(pid uint32) error {
	const processTerminate = 0x0001
	h, err := syscall.OpenProcess(processTerminate, false, pid)
	if err != nil {
		// O processo pode ter morrido sozinho entre a listagem e agora, o que
		// para o nosso proposito e sucesso.
		return nil
	}
	defer syscall.CloseHandle(h)
	return syscall.TerminateProcess(h, 0)
}

// RequestClose envia WM_CLOSE para as janelas de topo dos processos indicados,
// que e o equivalente a clicar no X. Devolve quantas janelas foram avisadas.
//
// Fechar assim da ao Discord a chance de encerrar direito; matar o processo
// fica como ultimo recurso.
func RequestClose(pids []uint32) int {
	wanted := make(map[uint32]bool, len(pids))
	for _, pid := range pids {
		wanted[pid] = true
	}

	var notified int
	enumWindows(func(hwnd uintptr) bool {
		if !isVisible(hwnd) {
			return true
		}
		if wanted[windowPID(hwnd)] {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
			notified++
		}
		return true
	})
	return notified
}

// HasWindowOfClass informa se algum dos processos ja abriu uma janela visivel
// da classe indicada. Para aplicativos Electron a classe e Chrome_WidgetWin_1,
// e a existencia dela e um sinal bem melhor de "terminou de carregar" do que a
// simples presenca do processo.
func HasWindowOfClass(pids []uint32, class string) bool {
	wanted := make(map[uint32]bool, len(pids))
	for _, pid := range pids {
		wanted[pid] = true
	}

	found := false
	enumWindows(func(hwnd uintptr) bool {
		if !isVisible(hwnd) || !wanted[windowPID(hwnd)] {
			return true
		}
		if strings.EqualFold(className(hwnd), class) {
			found = true
			return false
		}
		return true
	})
	return found
}

// enumWindows percorre as janelas de topo. O callback devolve false para parar.
func enumWindows(fn func(hwnd uintptr) bool) {
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		if fn(hwnd) {
			return 1
		}
		return 0
	})
	procEnumWindows.Call(cb, 0)
}

func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcess.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func isVisible(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

func className(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// utf16Name converte um campo de tamanho fixo terminado em zero.
func utf16Name(buf []uint16) string {
	for i, c := range buf {
		if c == 0 {
			return syscall.UTF16ToString(buf[:i])
		}
	}
	return syscall.UTF16ToString(buf)
}
