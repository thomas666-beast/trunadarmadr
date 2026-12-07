package peering

import "testing"

func TestTransitions(t *testing.T) {
	cases := []struct {
		from State
		ev   Event
		to   State
		ok   bool
	}{
		{StateNone, EvSendRequest, StateOutgoingPending, true},
		{StateNone, EvReceiveRequest, StateIncomingPending, true},
		{StateOutgoingPending, EvReceiveAccept, StateActive, true},
		{StateOutgoingPending, EvReceiveReject, StateRejected, true},
		{StateIncomingPending, EvAdminAccept, StateAwaitingConfirm, true},
		{StateIncomingPending, EvAdminReject, StateRejected, true},
		{StateAwaitingConfirm, EvReceiveConfirm, StateActive, true},
		{StateActive, EvRevoke, StateRevoked, true},
		{StateOutgoingPending, EvRevoke, StateRevoked, true},
		{StateRejected, EvSendRequest, StateOutgoingPending, true},
		{StateRevoked, EvReceiveRequest, StateIncomingPending, true},

		{StateNone, EvReceiveAccept, StateNone, false},
		{StateIncomingPending, EvReceiveConfirm, StateIncomingPending, false},
		{StateOutgoingPending, EvAdminAccept, StateOutgoingPending, false},
		{StateActive, EvSendRequest, StateActive, false},
		{StateActive, EvReceiveConfirm, StateActive, false},
		{StateRevoked, EvRevoke, StateRevoked, false},
		{StateNone, EvRevoke, StateNone, false},
	}
	for _, c := range cases {
		got, err := Next(c.from, c.ev)
		if c.ok && (err != nil || got != c.to) {
			t.Errorf("%q + %q: got %q err %v, want %q", c.from, c.ev, got, err, c.to)
		}
		if !c.ok && err == nil {
			t.Errorf("%q + %q should be rejected", c.from, c.ev)
		}
	}
}

func TestOnlyActiveCanExchangeMessages(t *testing.T) {
	for _, s := range []State{StateNone, StateOutgoingPending, StateIncomingPending,
		StateAwaitingConfirm, StateRejected, StateRevoked} {
		if CanExchangeMessages(s) {
			t.Errorf("state %q must not exchange messages", s)
		}
	}
	if !CanExchangeMessages(StateActive) {
		t.Error("active must exchange messages")
	}
}
