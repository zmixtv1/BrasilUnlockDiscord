package app

import "fmt"

// Codigos de saida. Cada falha previsivel tem o seu, para dar diagnostico
// quando o programa rodar na maquina de outra pessoa e a unica informacao
// disponivel for o codigo de retorno.
const (
	ExitOK              = 0
	ExitGeneric         = 1
	ExitNotWindows      = 2
	ExitNotAMD64        = 3
	ExitDiscordNotFound = 4
	ExitServerList      = 5
	ExitNoServers       = 6
	ExitDiscordKill     = 7
	ExitDiscordStart    = 8
	ExitDisconnect      = 9
)

// Error carrega uma mensagem pronta para o usuario final, em portugues, junto
// do erro tecnico que vai para o log.
type Error struct {
	Code    int
	UserMsg string
	Err     error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.UserMsg
	}
	return fmt.Sprintf("%s: %v", e.UserMsg, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

func fail(code int, msg string, err error) *Error {
	return &Error{Code: code, UserMsg: msg, Err: err}
}

// ExitCodeOf extrai o codigo de saida de um erro.
func ExitCodeOf(err error) int {
	if err == nil {
		return ExitOK
	}
	var e *Error
	if ok := asAppError(err, &e); ok {
		return e.Code
	}
	return ExitGeneric
}
