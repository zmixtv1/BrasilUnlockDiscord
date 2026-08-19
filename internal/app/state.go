package app

import "errors"

// State e uma etapa do fluxo.
type State int

const (
	StateStart State = iota
	StateCheckWindows
	StateFindDiscord
	StateBaselineIP
	StateFetchServers
	StateConnectVPN
	StateVerifyIP
	StateCloseDiscord
	StateStartDiscord
	StateWaitDiscord
	StateDisconnectVPN
	StateVerifyDisconnect
	StateCleanup
	StateDone
)

var stateNames = map[State]string{
	StateStart:            "START",
	StateCheckWindows:     "CHECK_WINDOWS",
	StateFindDiscord:      "FIND_DISCORD",
	StateBaselineIP:       "BASELINE_IP",
	StateFetchServers:     "FETCH_SERVERS",
	StateConnectVPN:       "CONNECT_VPN",
	StateVerifyIP:         "VERIFY_IP",
	StateCloseDiscord:     "CLOSE_DISCORD",
	StateStartDiscord:     "START_DISCORD",
	StateWaitDiscord:      "WAIT_DISCORD",
	StateDisconnectVPN:    "DISCONNECT_VPN",
	StateVerifyDisconnect: "VERIFY_DISCONNECT",
	StateCleanup:          "CLEANUP",
	StateDone:             "DONE",
}

func (s State) String() string {
	if n, ok := stateNames[s]; ok {
		return n
	}
	return "UNKNOWN"
}

func asAppError(err error, target **Error) bool {
	return errors.As(err, target)
}
