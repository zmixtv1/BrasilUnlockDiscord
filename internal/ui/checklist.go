// Package ui desenha o checklist de progresso no console.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Status e o estado visual de um passo.
type Status int

const (
	Pending Status = iota
	Running
	Done
	Warn
	Fail
)

const (
	reset  = "\033[0m"
	dim    = "\033[2m"
	green  = "\033[32m"
	yellow = "\033[33m"
	red    = "\033[31m"
	cyan   = "\033[36m"
)

var spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

// Step e uma linha do checklist.
type Step struct {
	Key    string
	Label  string
	Detail string
	Status Status

	// printed marca linhas ja emitidas no modo sem ANSI, para nao repeti-las.
	printed bool
}

// Checklist desenha o progresso.
//
// Com suporte a ANSI, o bloco inteiro e reescrito a cada mudanca e um spinner
// indica a etapa em andamento. Sem suporte (saida redirecionada para arquivo ou
// console antigo), cai para uma linha por mudanca de estado, sem redesenho.
type Checklist struct {
	mu       sync.Mutex
	out      io.Writer
	steps    []*Step
	vt       bool
	drawn    int
	frame    int
	closed   bool
	stopChan chan struct{}
	done     chan struct{}
}

// New cria o checklist. Passe vt=false para o modo sem redesenho.
func New(vt bool) *Checklist {
	c := &Checklist{
		out:      os.Stdout,
		vt:       vt,
		stopChan: make(chan struct{}),
		done:     make(chan struct{}),
	}
	if vt {
		go c.animate()
	} else {
		close(c.done)
	}
	return c
}

// Add registra um passo, na ordem em que sera exibido.
func (c *Checklist) Add(key, label string) {
	c.mu.Lock()
	c.steps = append(c.steps, &Step{Key: key, Label: label})
	c.mu.Unlock()
}

// Start, Done, Warn e Fail mudam o estado de um passo. Detail e o texto extra
// mostrado a direita do rotulo (pais obtido, IP, motivo do erro).
func (c *Checklist) Start(key string)        { c.set(key, Running, "") }
func (c *Checklist) Done(key, detail string) { c.set(key, Done, detail) }
func (c *Checklist) Warn(key, detail string) { c.set(key, Warn, detail) }
func (c *Checklist) Fail(key, detail string) { c.set(key, Fail, detail) }

// Detail atualiza so o texto extra, mantendo o passo em andamento.
func (c *Checklist) Detail(key, detail string) {
	c.mu.Lock()
	if s := c.find(key); s != nil {
		s.Detail = detail
	}
	c.mu.Unlock()
	c.render()
}

func (c *Checklist) set(key string, status Status, detail string) {
	c.mu.Lock()
	if s := c.find(key); s != nil {
		s.Status = status
		if detail != "" || status != Running {
			s.Detail = detail
		}
	}
	c.mu.Unlock()
	c.render()
}

func (c *Checklist) find(key string) *Step {
	for _, s := range c.steps {
		if s.Key == key {
			return s
		}
	}
	return nil
}

// Close encerra a animacao e deixa o desenho final na tela.
func (c *Checklist) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()

	if c.vt {
		close(c.stopChan)
		<-c.done
	}
	c.render()
	fmt.Fprintln(c.out)
}

// Printf escreve uma mensagem solta abaixo do checklist, preservando o desenho.
func (c *Checklist) Printf(format string, args ...any) {
	c.mu.Lock()
	c.drawn = 0 // forca o proximo desenho a comecar do zero, abaixo da mensagem
	c.mu.Unlock()
	fmt.Fprintf(c.out, format+"\n", args...)
	c.render()
}

func (c *Checklist) animate() {
	defer close(c.done)
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopChan:
			return
		case <-ticker.C:
			c.mu.Lock()
			running := false
			for _, s := range c.steps {
				if s.Status == Running {
					running = true
					break
				}
			}
			if running {
				c.frame++
			}
			c.mu.Unlock()
			if running {
				c.render()
			}
		}
	}
}

func (c *Checklist) render() {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.vt {
		c.renderPlainLocked()
		return
	}

	var b strings.Builder
	if c.drawn > 0 {
		// Sobe ate o topo do bloco e limpa daqui para baixo.
		fmt.Fprintf(&b, "\033[%dA\033[J", c.drawn)
	}

	fmt.Fprintf(&b, "  %sBrasilUnlockDiscord%s\n", cyan, reset)
	fmt.Fprintf(&b, "  %s%s%s\n", dim, strings.Repeat("─", 42), reset)
	lines := 2
	for _, s := range c.steps {
		fmt.Fprintln(&b, "  "+c.lineLocked(s))
		lines++
	}
	c.drawn = lines
	io.WriteString(c.out, b.String())
}

// renderPlainLocked imprime apenas o que mudou, para consoles sem ANSI.
func (c *Checklist) renderPlainLocked() {
	for _, s := range c.steps {
		if s.Status == Pending || s.Status == Running {
			continue
		}
		if s.printed {
			continue
		}
		s.printed = true
		fmt.Fprintln(c.out, "  "+plainLine(s))
	}
}

func (c *Checklist) lineLocked(s *Step) string {
	mark, color := marker(s, spinnerFrames[c.frame%len(spinnerFrames)])
	line := fmt.Sprintf("%s[%s]%s %s", color, mark, reset, s.Label)
	if s.Status == Pending {
		line = fmt.Sprintf("%s[ ] %s%s", dim, s.Label, reset)
	}
	if s.Detail != "" {
		line += fmt.Sprintf(" %s%s%s", dim, s.Detail, reset)
	}
	return line
}

func marker(s *Step, spin rune) (string, string) {
	switch s.Status {
	case Running:
		return string(spin), cyan
	case Done:
		return "✓", green
	case Warn:
		return "!", yellow
	case Fail:
		return "✗", red
	default:
		return " ", dim
	}
}

func plainLine(s *Step) string {
	mark := map[Status]string{Done: "OK", Warn: "!", Fail: "X"}[s.Status]
	line := fmt.Sprintf("[%s] %s", mark, s.Label)
	if s.Detail != "" {
		line += " " + s.Detail
	}
	return line
}
