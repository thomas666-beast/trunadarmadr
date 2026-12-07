package peering

import "fmt"

type State string

const (
	StateNone            State = ""
	StateOutgoingPending State = "outgoing_pending"
	StateIncomingPending State = "incoming_pending"
	StateAwaitingConfirm State = "awaiting_confirm"
	StateActive          State = "active"
	StateRejected        State = "rejected"
	StateRevoked         State = "revoked"
)

type Event string

const (
	EvSendRequest    Event = "send_request"
	EvReceiveRequest Event = "receive_request"
	EvReceiveAccept  Event = "receive_accept"
	EvReceiveReject  Event = "receive_reject"
	EvAdminAccept    Event = "admin_accept"
	EvAdminReject    Event = "admin_reject"
	EvReceiveConfirm Event = "receive_confirm"
	EvRevoke         Event = "revoke"
)

// There is deliberately no path from incoming_pending to active
// except through admin_accept and then a verified confirm.
var transitions = map[State]map[Event]State{
	StateNone: {
		EvSendRequest:    StateOutgoingPending,
		EvReceiveRequest: StateIncomingPending,
	},
	StateOutgoingPending: {
		EvReceiveAccept: StateActive,
		EvReceiveReject: StateRejected,
		EvRevoke:        StateRevoked,
	},
	StateIncomingPending: {
		EvAdminAccept: StateAwaitingConfirm,
		EvAdminReject: StateRejected,
		EvRevoke:      StateRevoked,
	},
	StateAwaitingConfirm: {
		EvReceiveConfirm: StateActive,
		EvRevoke:         StateRevoked,
	},
	StateActive: {
		EvRevoke: StateRevoked,
	},
	StateRejected: {
		EvSendRequest:    StateOutgoingPending,
		EvReceiveRequest: StateIncomingPending,
	},
	StateRevoked: {
		EvSendRequest:    StateOutgoingPending,
		EvReceiveRequest: StateIncomingPending,
	},
}

func Next(s State, ev Event) (State, error) {
	if to, ok := transitions[s][ev]; ok {
		return to, nil
	}
	return s, fmt.Errorf("event %q not allowed in state %q", ev, s)
}

// CanExchangeMessages is true only for an active peering.
func CanExchangeMessages(s State) bool { return s == StateActive }
