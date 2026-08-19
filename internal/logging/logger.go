// Package logging configura o logger de arquivo do BrasilUnlockDiscord.
//
// Os logs vao apenas para arquivo (nao para o console), porque o console e
// redesenhado pelo checklist da UI e qualquer escrita concorrente o corromperia.
// A flag --verbose habilita tambem a saida no stderr, para desenvolvimento.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const retention = 14 * 24 * time.Hour

// Dir devolve %LOCALAPPDATA%\BrasilUnlockDiscord (raiz dos dados do app).
func Dir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "BrasilUnlockDiscord")
}

// LogDir devolve o diretorio onde os arquivos de log sao gravados.
func LogDir() string { return filepath.Join(Dir(), "logs") }

// New abre o log do dia e devolve o logger junto de uma funcao de fechamento.
// Se o arquivo nao puder ser aberto, devolve um logger que descarta tudo em vez
// de falhar: nao ter log nunca deve impedir o programa de rodar.
func New(verbose bool) (*slog.Logger, func()) {
	dir := LogDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return slog.New(&handler{w: io.Discard}), func() {}
	}
	go cleanup(dir)

	name := filepath.Join(dir, "brasilunlockdiscord-"+time.Now().Format("2006-01-02")+".log")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return slog.New(&handler{w: io.Discard}), func() {}
	}

	var w io.Writer = f
	if verbose {
		w = io.MultiWriter(f, os.Stderr)
	}
	return slog.New(&handler{w: w}), func() { _ = f.Close() }
}

// cleanup remove logs antigos. Roda em background e ignora erros de proposito.
func cleanup(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	limit := time.Now().Add(-retention)
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "brasilunlockdiscord-") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(limit) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
}

// handler emite linhas no formato "2006-01-02 15:04:05 [INFO] mensagem k=v".
type handler struct {
	w     io.Writer
	attrs []slog.Attr
}

func (h *handler) Enabled(context.Context, slog.Level) bool { return true }

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Time.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, " [%s] %s", level(r.Level), r.Message)

	write := func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value.Any())
		return true
	}
	for _, a := range h.attrs {
		write(a)
	}
	r.Attrs(write)

	b.WriteByte('\n')
	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := &handler{w: h.w, attrs: make([]slog.Attr, 0, len(h.attrs)+len(attrs))}
	next.attrs = append(next.attrs, h.attrs...)
	next.attrs = append(next.attrs, attrs...)
	return next
}

func (h *handler) WithGroup(string) slog.Handler { return h }

func level(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "ERROR"
	case l >= slog.LevelWarn:
		return "WARN"
	case l >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}
